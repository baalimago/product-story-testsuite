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
	board   string
	url     string
	fetch   bool
	dirs    []string
}

// Command returns the site command.
func Command() *command {
	c := &command{}
	fs := flag.NewFlagSet("site", flag.ContinueOnError)
	fs.StringVar(&c.out, "out", "site", "directory to write the website into")
	fs.StringVar(&c.specs, "specs", "specs", "the spec versions, for the story's changelog lines")
	fs.StringVar(&c.board, "board", "leaderboard", "the leaderboard archive runs are added to and the page is built from; empty to build from the given runs only")
	fs.StringVar(&c.url, "url", site.URL, "where the site is served, for canonical links, link previews, the sitemap and llms.txt")
	fs.BoolVar(&c.fetch, "fetch", false, "have the page load site.json instead of inlining it: a smaller page that needs a web server (the deploy uses it)")
	c.flagset = fs
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string {
	return "add runs to the leaderboard and build its website"
}

func (c *command) Help() string {
	return `site [-out dir] [-board dir] [-specs dir] [-url url] [-fetch] [<results-dir>...]
Adds the given runs to the leaderboard archive (-board, default
leaderboard/: run.json and steps.jsonl of each run, small enough to
commit) and builds the website from every run in it. Run it after each
psts grade and commit the archive, and the leaderboard grows: runs are
compared within a story (same prompts, session length, database and
speed gate) and can be filtered by model, harness version and language.
A run added again replaces its copy. Without results directories it
rebuilds from the archive alone.
Writes to -out:
	index.html     the method, then the results with filters
	site.json      the numbers the page draws
	data/*.csv     the CSV files of psts report
	index.md       the page as Markdown, leaderboard included (also llms-full.txt)
	llms.txt       an index of the site for AI agents
	robots.txt, sitemap.xml, og.png, favicon.svg
	-out           output directory (default site)
	-board         leaderboard archive (default leaderboard; empty: use only the given runs)
	-specs         spec directory, for the release notes (default specs)
	-fetch         load site.json instead of inlining it (needs a web server)
	-url           where the site is served (default https://product-story-testsuite.wasmer.app)`
}

func (c *command) Setup(context.Context) error {
	var pos []string
	for rest := c.flagset.Args(); len(rest) > 0; rest = c.flagset.Args() {
		pos = append(pos, rest[0])
		if err := c.flagset.Parse(rest[1:]); err != nil {
			return err
		}
	}
	if len(pos) == 0 && c.board == "" {
		return errors.New("usage: psts site [-out dir] [-board dir] <results-dir>..., e.g. psts site results")
	}
	c.dirs = pos
	return nil
}

func (c *command) Run(context.Context) error {
	from := c.dirs
	if c.board != "" {
		if len(c.dirs) > 0 {
			n, err := site.Archive(c.board, c.dirs)
			if err != nil {
				return err
			}
			fmt.Printf("%d run(s) added to %s\n", n, c.board)
		}
		from = []string{filepath.Join(c.board, "runs")}
	}
	d, err := report.Load(from)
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
	s := site.Build(d, story, time.Now())
	s.URL = c.url
	s.Fetch = c.fetch
	if err := site.Write(c.out, s); err != nil {
		return err
	}
	fmt.Printf("%d run(s) → %s\n", len(d.Runs), filepath.Join(c.out, "index.html"))
	return nil
}
