package report

import (
	"bytes"
	"encoding/csv"
	"math"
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

func TestStat(t *testing.T) {
	s := stat([]float64{3, 1, math.NaN(), 2, 10})
	if s.N != 4 || s.Mean != 4 || s.Median != 2.5 || s.Min != 1 || s.Max != 10 || math.Abs(s.SD-4.0825) > 0.001 {
		t.Fatalf("%+v", s)
	}
	if one := stat([]float64{5}); one.N != 1 || one.Mean != 5 || !math.IsNaN(one.SD) {
		t.Fatalf("one value: %+v", one)
	}
	if none := stat([]float64{math.NaN()}); none.N != 0 || !math.IsNaN(none.Mean) {
		t.Fatalf("no values: %+v", none)
	}
}

func TestGroupsByLanguageHarnessModel(t *testing.T) {
	d := sample()
	extra := d.Runs[0]
	extra.Run, extra.HarnessCostUSD = "c", 3
	d.Runs[0].HarnessCostUSD = 1
	d.Runs = append(d.Runs, extra)
	gs := Groups(d)
	if len(gs) != 2 || gs[0].Name != "go · claude-code" || len(gs[0].Runs) != 2 || len(gs[1].Runs) != 1 {
		t.Fatalf("groups %+v", gs)
	}
	rows, _ := groupTables(d)
	for _, r := range rows {
		if r.Group == "go · claude-code" && r.Metric == "Cost reported by the harness" {
			if r.Runs != 2 || r.Mean != 2 || r.Min != 1 || r.Max != 3 {
				t.Fatalf("cost over the go runs: %+v", r)
			}
			return
		}
	}
	t.Fatal("no cost row for go")
}
