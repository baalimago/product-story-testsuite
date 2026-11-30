// Package list is the psts list command: it prints the tests that apply to
// one spec version.
package list

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/baalimago/product-story-testsuite/internal/suite"
	_ "github.com/baalimago/product-story-testsuite/internal/tests/v1"
)

type command struct {
	flagset *flag.FlagSet
	version string
	stdout  io.Writer
}

// Command returns the list command.
func Command() *command {
	c := &command{stdout: os.Stdout}
	c.flagset = flag.NewFlagSet("list", flag.ContinueOnError)
	c.flagset.StringVar(&c.version, "version", "", "spec version (required)")
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string { return "list the tests for one version" }

func (c *command) Help() string {
	return `list -version X.Y.Z
Prints the ID and title of every test that applies to the version, one per line.
	-version  spec version (required)`
}

func (c *command) Setup(context.Context) error {
	if c.version == "" {
		return errors.New("-version is required, e.g. -version 1.1.0")
	}
	return nil
}

func (c *command) Run(context.Context) error {
	v, err := suite.ParseVersion(c.version)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
	for _, tc := range suite.Select(v, nil) {
		fmt.Fprintf(w, "%s\t%s\n", tc.ID, tc.Title)
	}
	return w.Flush()
}
