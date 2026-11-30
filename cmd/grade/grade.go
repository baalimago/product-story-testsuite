// Package grade is the psts grade command: it runs the hidden tests for one
// spec version against an implementation and reports the failures.
package grade

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
	// The test packages register their tests in init.
	_ "github.com/baalimago/product-story-testsuite/internal/tests/v1"
)

type command struct {
	flagset   *flag.FlagSet
	version   string
	baseURL   string
	specs     string
	run       string
	jsonOut   string
	reportOut string
	maxGroups int
	wait      time.Duration
	stdout    io.Writer
}

// Command returns the grade command.
func Command() *command {
	c := &command{stdout: os.Stdout}
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.StringVar(&c.version, "version", "", "spec version to test against (required)")
	fs.StringVar(&c.baseURL, "base-url", "http://localhost:8080", "where the implementation listens")
	fs.StringVar(&c.specs, "specs", "specs", "directory holding <version>/openapi.yaml")
	fs.StringVar(&c.run, "run", "", "only run tests whose ID matches this regexp")
	fs.StringVar(&c.jsonOut, "json", "", "also write the full JSON summary to this file")
	fs.StringVar(&c.reportOut, "report", "", "write the Markdown report to this file instead of stdout")
	fs.IntVar(&c.maxGroups, "max-problems", 25, "cap on distinct problems in the report; 0 = all")
	fs.DurationVar(&c.wait, "wait", 30*time.Second, "how long to wait for GET /health before testing")
	c.flagset = fs
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string { return "grade an implementation against one spec version" }

func (c *command) Help() string {
	return `grade -version X.Y.Z [-base-url url] [-run regexp] [-report file] [-json file]
Runs every test whose [since, until) window holds the version against the
implementation at -base-url, checking each response against
<specs>/<version>/openapi.yaml. Prints a Markdown report that groups failures
by root cause, most damaging first. Exits 1 if any test failed.
	-version       spec version to test against (required)
	-base-url      where the implementation listens (default http://localhost:8080)
	-specs         directory holding <version>/openapi.yaml (default specs)
	-run           only run tests whose ID matches this regexp
	-report        write the Markdown report to this file instead of stdout
	-json          also write the full JSON summary to this file
	-max-problems  cap on distinct problems in the report; 0 = all (default 25)
	-wait          how long to wait for GET /health before testing (default 30s)`
}

// errFailed is returned when tests ran and some failed, so the exit code is 1.
var errFailed = errors.New("tests failed")

func (c *command) Setup(context.Context) error {
	if c.version == "" {
		return errors.New("-version is required, e.g. -version 1.1.0")
	}
	return nil
}

func (c *command) Run(ctx context.Context) error {
	v, err := suite.ParseVersion(c.version)
	if err != nil {
		return err
	}
	env, err := suite.NewEnv(c.baseURL, filepath.Join(c.specs, v.String(), "openapi.yaml"), v)
	if err != nil {
		return err
	}
	var filter *regexp.Regexp
	if c.run != "" {
		if filter, err = regexp.Compile(c.run); err != nil {
			return fmt.Errorf("-run: %w", err)
		}
	}
	if err := waitHealthy(ctx, c.baseURL, c.wait); err != nil {
		// Not fatal: the tests then fail with transport errors, which the
		// report explains to the agent.
		fmt.Fprintln(os.Stderr, err)
	}

	summary := suite.Summarise(v, suite.Run(env, suite.Select(v, filter)))

	out := c.stdout
	if c.reportOut != "" {
		f, err := os.Create(c.reportOut)
		if err != nil {
			return err
		}
		defer f.Close()
		out = f
	}
	suite.WriteReport(out, summary, c.maxGroups)
	if c.jsonOut != "" {
		b, err := json.MarshalIndent(summary, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(c.jsonOut, b, 0o644); err != nil {
			return err
		}
	}
	if summary.Failed > 0 {
		return fmt.Errorf("%w: %d of %d", errFailed, summary.Failed, summary.Total)
	}
	return nil
}

func waitHealthy(ctx context.Context, baseURL string, d time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	client := &http.Client{Timeout: time.Second}
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
		if err != nil {
			return err
		}
		if resp, err := client.Do(req); err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("service at %s did not report healthy within %s", baseURL, d)
		case <-time.After(200 * time.Millisecond):
		}
	}
}
