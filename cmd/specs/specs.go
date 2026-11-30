// Package specs is the psts specs command: checks over the spec series.
package specs

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd"

	"github.com/baalimago/product-story-testsuite/internal/speclint"
)

type command struct {
	flagset *flag.FlagSet
	subs    map[string]cmd.Command
}

// Command returns the specs command and its subcommands.
func Command() *command {
	return &command{
		flagset: flag.NewFlagSet("specs", flag.ContinueOnError),
		subs:    map[string]cmd.Command{"lint": newLint()},
	}
}

func (c *command) Flagset() *flag.FlagSet              { return c.flagset }
func (c *command) Subcommands() map[string]cmd.Command { return c.subs }
func (c *command) Describe() string                    { return "check the spec series" }
func (c *command) Help() string {
	return "specs <subcommand>. Checks over specs/<version>/openapi.yaml."
}
func (c *command) Setup(context.Context) error { return nil }
func (c *command) Run(context.Context) error {
	return errors.New("specs needs a subcommand, e.g. 'psts specs lint'")
}

type lint struct {
	flagset *flag.FlagSet
	dir     string
	stdout  io.Writer
}

func newLint() *lint {
	l := &lint{stdout: os.Stdout}
	l.flagset = flag.NewFlagSet("lint", flag.ContinueOnError)
	l.flagset.StringVar(&l.dir, "specs", "specs", "directory holding <version>/openapi.yaml")
	return l
}

func (l *lint) Flagset() *flag.FlagSet      { return l.flagset }
func (l *lint) Describe() string            { return "validate every spec" }
func (l *lint) Setup(context.Context) error { return nil }
func (l *lint) Help() string {
	return `lint [-specs dir]
Validates every <dir>/<version>/openapi.yaml as OpenAPI 3.1 and checks the
suite's own rules: info.version matches the folder, every version has a
CHANGES.md, operationIds are unique, tags are described, and every operation
documents a response. Exits 1 on any problem.
	-specs  directory holding <version>/openapi.yaml (default specs)`
}

func (l *lint) Run(ctx context.Context) error {
	results, err := speclint.Dir(ctx, l.dir)
	if err != nil {
		return err
	}
	problems := 0
	for _, r := range results {
		if len(r.Problems) == 0 {
			fmt.Fprintf(l.stdout, "ok    %s\n", r.Version)
			continue
		}
		problems += len(r.Problems)
		fmt.Fprintf(l.stdout, "FAIL  %s\n", r.Version)
		for _, p := range r.Problems {
			fmt.Fprintf(l.stdout, "      %s\n", p)
		}
	}
	if problems > 0 {
		return fmt.Errorf("%d problems in the specs", problems)
	}
	return nil
}
