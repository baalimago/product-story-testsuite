// Package site is the psts site command: the public website of the
// benchmark, built from finished runs.
package site

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/report"
	"github.com/baalimago/product-story-testsuite/internal/site"
)

type command struct {
	flagset *flag.FlagSet
	out     string
	specs   string
	dirs    []string
}

// Command returns the site command.
func Command() *command {
	c := &command{}
	fs := flag.NewFlagSet("site", flag.ContinueOnError)
	fs.StringVar(&c.out, "out", "site", "directory to write the website into")
	fs.StringVar(&c.specs, "specs", "specs", "the spec versions, for the story's changelog lines")
	c.flagset = fs
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string {
	return "build the public website: the story, the method and the results"
}

func (c *command) Help() string {
	return `site [-out dir] [-specs dir] <results-dir>...
Builds a static website that explains the benchmark and shows what the
runs found, language by language. Reads the same results directories as
psts report, and the CHANGES.md of every version in -specs for the story.
Writes to -out:
	index.html     the finding, every run release by release, languages compared
	story.html     the releases and how the runs did at each
	results.html   every measure across the story, failures, every run
	method.html    how a run is graded and measured
	site.json      the numbers the charts draw
	data/*.csv     the CSV files of psts report
Each page carries its own styles, scripts and data: open it from disk or
serve the directory as it is.
	-out           output directory (default site)
	-specs         spec directory (default specs)`
}

func (c *command) Setup(context.Context) error {
	var pos []string
	for rest := c.flagset.Args(); len(rest) > 0; rest = c.flagset.Args() {
		pos = append(pos, rest[0])
		if err := c.flagset.Parse(rest[1:]); err != nil {
			return err
		}
	}
	if len(pos) == 0 {
		return errors.New("usage: psts site [-out dir] <results-dir>..., e.g. psts site results")
	}
	c.dirs = pos
	return nil
}

func (c *command) Run(context.Context) error {
	d, err := report.Load(c.dirs)
	if err != nil {
		return err
	}
	story, err := site.LoadStory(c.specs)
	if err != nil {
		return err
	}
	data := filepath.Join(c.out, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		return err
	}
	if err := report.WriteCSVs(data, d); err != nil {
		return err
	}
	if err := site.Write(c.out, site.Build(d, story, time.Now())); err != nil {
		return err
	}
	fmt.Printf("%d run(s) → %s\n", len(d.Runs), filepath.Join(c.out, "index.html"))
	return nil
}
