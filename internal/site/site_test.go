package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
	"github.com/baalimago/product-story-testsuite/internal/report"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

func sample() report.Data {
	at := time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC)
	return report.Data{
		Analysis: map[string]analysis.Run{},
		Runs: []results.Run{
			{
				Schema: 1, Run: "go-1", Language: "go", LanguageName: "Go 1.27", Harness: "claude-code", Started: at, HarnessCostUSD: 3,
				Versions: []results.Version{
					{Version: "1.0.0", Passed: true, HarnessCostUSD: 1, TestsTotal: 10, FinalPassed: 10},
					{Version: "1.1.0", Passed: true, FixRounds: 2, HarnessCostUSD: 2, TestsTotal: 20, FinalPassed: 20},
				},
			},
			{
				Schema: 1, Run: "rust-1", Language: "rust", LanguageName: "Rust 1.92", Harness: "claude-code", Started: at, HarnessCostUSD: 2,
				Versions: []results.Version{
					{Version: "1.0.0", Passed: true, HarnessCostUSD: 1, TestsTotal: 10, FinalPassed: 10},
					{Version: "1.1.0", TooSlow: true, HarnessCostUSD: 1, TestsTotal: 20, FinalPassed: 20},
				},
			},
			{
				Schema: 1, Run: "rust-2", Language: "rust", LanguageName: "Rust 1.92", Harness: "claude-code", Started: at.Add(time.Hour),
				HarnessCostUSD: 9, Stopped: "interrupt signal received",
				Versions: []results.Version{{Version: "1.0.0", HarnessCostUSD: 9, TestsTotal: 10, FinalPassed: 4}},
			},
		},
		Steps: []results.Step{
			{Run: "rust-1", Version: "1.1.0", Phase: results.PhaseBench, Detail: "too slow: seeding: POST /animals/import: Post \"http://x\": context deadline exceeded"},
		},
	}
}

func TestBuild(t *testing.T) {
	s := Build(sample(), []Release{{Version: "1.0.0", Kind: "major"}, {Version: "1.1.0", Kind: "minor"}}, time.Now())
	if len(s.Versions) != 2 || len(s.Runs) != 3 || len(s.Langs) != 2 {
		t.Fatalf("versions %v, runs %d, langs %d", s.Versions, len(s.Runs), len(s.Langs))
	}
	// Rust's colour comes before Go's whatever the input order.
	if s.Langs[0].Key != "rust" || s.Langs[1].Key != "go" {
		t.Errorf("language order %s, %s", s.Langs[0].Key, s.Langs[1].Key)
	}
	rust := s.Langs[0]
	if rust.Runs != 2 || rust.Complete != 1 || rust.Cost.Mean != 2 {
		t.Errorf("rust: %+v; the stopped run must stay out of the means", rust)
	}
	var r1 Run
	for _, r := range s.Runs {
		if r.Name == "rust-1" {
			r1 = r
		}
	}
	if c := r1.Cells[1]; c.Status != "slow" || c.Why != "seeding timed out at POST /animals/import" || c.CumCost != 2 {
		t.Errorf("rust-1 at 1.1.0: %+v", c)
	}
	if s.Runs[2].Cells[1].Status != "fixed" {
		t.Errorf("go at 1.1.0: %+v", s.Runs[2].Cells[1])
	}
	if s.Releases[1].Fixed != 1 || s.Releases[1].Slow != 1 || s.Releases[0].Failed != 1 {
		t.Errorf("releases: %+v", s.Releases)
	}
	if s.Findings.Cheapest.Key != "rust" || s.Findings.Furthest.Key != "go" || s.Findings.AllPassed != 1 {
		t.Errorf("findings: %+v", s.Findings)
	}
	if !strings.Contains(s.Findings.Lead, "single complete run") {
		t.Errorf("lead should warn about one run: %q", s.Findings.Lead)
	}
}

func TestWriteAndStory(t *testing.T) {
	story, err := LoadStory(filepath.Join("..", "..", "specs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(story) == 0 || story[0].Version != "1.0.0" || story[0].Intro == "" {
		t.Fatalf("story: %+v", story)
	}
	for _, r := range story {
		if r.Version == "2.0.0" && r.Kind != "major" {
			t.Errorf("2.0.0 is %s", r.Kind)
		}
		if r.Version == "1.1.1" && (r.Kind != "patch" || !strings.Contains(r.Intro, "weight")) {
			t.Errorf("1.1.1: %+v", r)
		}
	}
	dir := t.TempDir()
	if err := Write(dir, Build(sample(), story, time.Now())); err != nil {
		t.Fatal(err)
	}
	for _, p := range Pages {
		b, err := os.ReadFile(filepath.Join(dir, p.File))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), `id="psts-data"`) || !strings.Contains(string(b), "</html>") {
			t.Errorf("%s is missing its data or is cut short", p.File)
		}
	}
}
