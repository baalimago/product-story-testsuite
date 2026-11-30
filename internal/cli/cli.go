// Package cli is the psts command surface: the command map handed to
// go_away_boilerplate's cmd.Run, including the man page.
package cli

import (
	"context"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd"

	"github.com/baalimago/product-story-testsuite/cmd/list"
	"github.com/baalimago/product-story-testsuite/cmd/specs"
	"github.com/baalimago/product-story-testsuite/cmd/test"
	"github.com/baalimago/product-story-testsuite/internal/app"
)

const usage = `psts - the product story test suite

Usage: psts <command> [flags]

Commands:
%v
Run 'psts <command> -h' for a command's flags, or 'psts man' for the manual.
`

// Run dispatches args and returns the process exit code.
func Run(ctx context.Context, args []string) int {
	return cmd.Run(ctx, args, Commands(binaryName(args)), usage)
}

// Commands is the command tree, man page included.
func Commands(name string) map[string]cmd.Command {
	commands := map[string]cmd.Command{
		"test|t":    test.Command(),
		"list|l":    list.Command(),
		"specs|s":   specs.Command(),
		"version|v": versionCommand{},
	}
	commands["man"] = cmd.NewManCommand(cmd.ManCommandConfig{
		Installer: func() (cmd.ManInstaller, error) {
			return cmd.ManInstaller{
				Page: cmd.ManPage{
					Name:        name,
					Summary:     "run the hidden Kennel API test suite against an implementation",
					Synopsis:    "<command> [flags]",
					Version:     manVersion(),
					Description: description,
					HomeDir:     os.Getenv("HOME"),
					Sections: []cmd.ManSection{
						{Title: "EXIT STATUS", Body: "0 when every selected test passed or a check succeeded,\n1 when a test failed, a spec is invalid, or the arguments are wrong."},
						{Title: "SEE ALSO", Body: "docs/TESTS.md, docs/HARNESS.md and docs/ROADMAP.md in the repository."},
					},
				},
				Commands: func() map[string]cmd.Command {
					page := maps.Clone(commands)
					page["completion"] = cmd.NewCompletionCommand(name)
					return page
				},
				Env: cmd.OSManEnv(),
			}, nil
		},
	})
	return commands
}

const description = `psts runs black-box HTTP tests against a running implementation of one
version of the Kennel API, and writes a Markdown report that groups failures
by root cause, meant to be handed back to the agent that wrote the
implementation. Every response is also checked against that version's
OpenAPI spec.

The specs live in specs/<version>/openapi.yaml; 'psts specs lint' checks
them.`

func binaryName(args []string) string {
	if len(args) == 0 || args[0] == "" {
		return "psts"
	}
	return filepath.Base(args[0])
}

// manVersion is the footer version: the release version with a leading v,
// or empty for a development build.
func manVersion() string {
	if strings.HasSuffix(app.Version, "-dev") {
		return ""
	}
	return "v" + strings.TrimPrefix(app.Version, "v")
}

type versionCommand struct{}

func (versionCommand) Setup(context.Context) error { return nil }

func (versionCommand) Run(context.Context) error {
	_, err := fmt.Println(app.VersionLine())
	return err
}

func (versionCommand) Help() string     { return "version. Prints the psts version." }
func (versionCommand) Describe() string { return "print the version" }

var versionFlags = flag.NewFlagSet("version", flag.ContinueOnError)

func (versionCommand) Flagset() *flag.FlagSet { return versionFlags }
