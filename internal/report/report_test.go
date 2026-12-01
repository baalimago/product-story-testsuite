package report

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
)

func sample() Data {
	at := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	return Data{
		Runs: []results.Run{
			{
				Schema: 1, Run: "a", Language: "go", Harness: "claude-code", Started: at, TokensTotal: 1000, VersionsPassed: 1,
				Versions: []results.Version{{Version: "1.0.0", Passed: true, TokensTotal: 400, TestsTotal: 10, FirstTryPassed: 10}, {Version: "1.1.0", TokensTotal: 600, Bench: []results.Bench{{Scenario: "lookup", P99Ms: 3.2, Requests: 1000, CPUSeconds: 2}}}},
			},
			{
				Schema: 1, Run: "b", Language: "rust", Harness: "claude-code", Started: at,
				Versions: []results.Version{{Version: "1.0.0", TokensTotal: 900}},
			},
		},
	}
}

func TestVersionsCSVIsFlat(t *testing.T) {
	var rows []versionRow
	for _, r := range sample().Runs {
		for _, v := range r.Versions {
			rows = append(rows, versionRow{r.Run, r.Language, r.Harness, r.Model, v})
		}
	}
	var b bytes.Buffer
	if err := writeCSV(&b, rows); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&b).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 4 || recs[0][0] != "run" || recs[0][4] != "version" || recs[2][4] != "1.1.0" || recs[3][1] != "rust" {
		t.Fatalf("unexpected table %v", recs)
	}
}

func TestHTMLHasEveryRunAndLanguage(t *testing.T) {
	var b bytes.Buffer
	if err := WriteHTML(&b, sample()); err != nil {
		t.Fatal(err)
	}
	page := b.String()
	for _, want := range []string{"go · claude-code", "rust · claude-code", "Tokens so far", "Benchmark lookup: p99 latency", "<svg", "var(--s2)"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "NaN") {
		t.Error("a missing version leaked NaN into the page")
	}
}

func TestNiceMax(t *testing.T) {
	for in, want := range map[float64]float64{0: 1, 0.3: 0.5, 7: 10, 140_900: 200_000, 151: 200, 4.9: 5} {
		if got := niceMax(in); got != want {
			t.Errorf("niceMax(%v) = %v, want %v", in, got, want)
		}
	}
}
