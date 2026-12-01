// Package report is the psts report command: it compares finished runs.
package report

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baalimago/product-story-testsuite/internal/report"
)

type command struct {
	flagset *flag.FlagSet
	out     string
	dirs    []string
}

// Command returns the report command.
func Command() *command {
	c := &command{}
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.StringVar(&c.out, "out", "report", "directory for report.html and the CSV files")
	c.flagset = fs
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string {
	return "compare finished runs, grouped by language, in charts and CSV"
}

func (c *command) Help() string {
	return `report [-out dir] <results-dir>...
Reads run.json and steps.jsonl from each results directory (a directory
holding several runs, such as results/, is searched one level down), and
each run's workspace and agent logs for code and agent metrics. Runs are
grouped by language, harness and model, and compared by their mean and
spread. Writes to -out:
	report.html     groups, spread across runs, the story version by
	                version, and every run in detail
	runs.csv        one row per run
	versions.csv    one row per run and spec version
	steps.csv       one row per phase: agent, build, start, test, bench
	bench.csv       one row per benchmark scenario
	code.csv        code and agent metrics per run and version
	groups.csv      each metric per group: mean, median, sd, min, max
	similarity.csv  code similarity per pair of runs in a group
	-out           output directory (default report)`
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
		return errors.New("usage: psts report [-out dir] <results-dir>..., e.g. psts report results")
	}
	c.dirs = pos
	return nil
}

func (c *command) Run(context.Context) error {
	d, err := report.Load(c.dirs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(c.out, 0o755); err != nil {
		return err
	}
	if err := report.WriteCSVs(c.out, d); err != nil {
		return err
	}
	f, err := os.Create(filepath.Join(c.out, "report.html"))
	if err != nil {
		return err
	}
	if err := report.WriteHTML(f, d); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Printf("%d run(s) → %s\n", len(d.Runs), filepath.Join(c.out, "report.html"))
	return nil
}
