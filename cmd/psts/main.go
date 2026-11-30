// Command psts runs the hidden test suite against a running implementation.
//
//	psts test -version 1.1.0 -base-url http://localhost:8080
//
// It prints a Markdown bug report (the text handed back to the agent) and
// can write the full JSON summary for scoring. Exit status is 1 if any test
// failed, 2 on usage or setup errors.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
	_ "github.com/baalimago/product-story-testsuite/internal/tests/v1"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "test":
		os.Exit(cmdTest(os.Args[2:]))
	case "list":
		os.Exit(cmdList(os.Args[2:]))
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: psts test|list -version X.Y.Z [flags]")
	os.Exit(2)
}

func cmdList(args []string) int {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	version := fs.String("version", "", "spec version")
	_ = fs.Parse(args)
	v, err := suite.ParseVersion(*version)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, tc := range suite.Select(v, nil) {
		fmt.Printf("%s\t%s\n", tc.ID, tc.Title)
	}
	return 0
}

func cmdTest(args []string) int {
	fs := flag.NewFlagSet("test", flag.ExitOnError)
	version := fs.String("version", "", "spec version to test against (required)")
	baseURL := fs.String("base-url", "http://localhost:8080", "where the implementation listens")
	specs := fs.String("specs", "specs", "directory holding <version>/openapi.yaml")
	run := fs.String("run", "", "only run tests whose ID matches this regexp")
	jsonOut := fs.String("json", "", "write the full JSON summary here")
	reportOut := fs.String("report", "", "write the Markdown report here instead of stdout")
	maxGroups := fs.Int("max-problems", 25, "cap on distinct problems in the report (0 = all)")
	wait := fs.Duration("wait", 30*time.Second, "how long to wait for GET /health before giving up")
	_ = fs.Parse(args)

	v, err := suite.ParseVersion(*version)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	env, err := suite.NewEnv(*baseURL, filepath.Join(*specs, v.String(), "openapi.yaml"), v)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var filter *regexp.Regexp
	if *run != "" {
		if filter, err = regexp.Compile(*run); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	if err := waitHealthy(*baseURL, *wait); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	results := suite.Run(env, suite.Select(v, filter))
	summary := suite.Summarise(v, results)

	out := os.Stdout
	if *reportOut != "" {
		f, err := os.Create(*reportOut)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		defer f.Close()
		out = f
	}
	suite.WriteReport(out, summary, *maxGroups)
	if *jsonOut != "" {
		b, _ := json.MarshalIndent(summary, "", "  ")
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	if summary.Failed > 0 {
		return 1
	}
	return 0
}

// waitHealthy polls GET /health. Failing to become healthy is not fatal here:
// the tests then fail with transport errors, which the report explains.
func waitHealthy(baseURL string, d time.Duration) error {
	deadline := time.Now().Add(d)
	c := &http.Client{Timeout: time.Second}
	for {
		resp, err := c.Get(baseURL + "/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service at %s did not report healthy within %s", baseURL, d)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
