package site

import (
	"encoding/json"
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
	d := sample()
	d.Runs[0].HarnessVersion = "2.1.333 (Claude Code)"
	d.Runs[0].Models = []results.ModelUse{{Model: "claude-sonnet-5-5", CostUSD: 3}}
	s := Build(d, []Release{{Version: "1.0.0", Kind: "major"}, {Version: "1.1.0", Kind: "minor"}, {Version: "2.0.0", Kind: "major"}}, time.Now())
	if len(s.Tracks) != 1 || len(s.Runs) != 3 || len(s.Langs) != 2 {
		t.Fatalf("tracks %+v, runs %d, langs %+v", s.Tracks, len(s.Runs), s.Langs)
	}
	// The track runs to its last version, not the story's.
	if v := s.Tracks[0].Versions; len(v) != 2 || s.Tracks[0].Majors[0] != 0 {
		t.Errorf("track versions %v, majors %v", v, s.Tracks[0].Majors)
	}
	// Rust's colour comes before Go's whatever the input order.
	if s.Langs[0].Key != "rust" || s.Langs[1].Key != "go" {
		t.Errorf("language order %+v", s.Langs)
	}
	byName := map[string]Run{}
	for _, r := range s.Runs {
		byName[r.Name] = r
	}
	if r := byName["go-1"]; r.Model != "claude-sonnet-5-5" || r.HarnessVersion != "2.1.333" || r.Passed != 2 || r.Cells[1].Status != "fixed" {
		t.Errorf("go-1: %+v", r)
	}
	if c := byName["rust-1"].Cells[1]; c.Status != "slow" || c.Why != "seeding timed out at POST /animals/import" {
		t.Errorf("rust-1 at 1.1.0: %+v", c)
	}
	if r := byName["rust-2"]; r.Complete || r.Cells[1].Status != "none" || r.Cells[0].Status != "failed" {
		t.Errorf("rust-2: %+v", r)
	}
}

func TestTracksSeparateStories(t *testing.T) {
	d := sample()
	d.Runs[1].Prompts = "v9"
	if s := Build(d, nil, time.Now()); len(s.Tracks) != 2 {
		t.Errorf("runs with different prompts share a track: %+v", s.Tracks)
	}
}

func TestArchive(t *testing.T) {
	src := filepath.Join(t.TempDir(), "go-1")
	if err := os.MkdirAll(filepath.Join(src, "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := sample().Runs[0]
	b, _ := json.Marshal(run)
	os.WriteFile(filepath.Join(src, "run.json"), b, 0o644)
	os.WriteFile(filepath.Join(src, "steps.jsonl"), nil, 0o644)
	os.WriteFile(filepath.Join(src, "logs", "1.0.0-r0-agent.log"), []byte(`{"type":"system","subtype":"init","model":"claude-sonnet-5-5"}
{"type":"result","modelUsage":{"claude-sonnet-5-5":{"costUSD":1.5,"outputTokens":10},"claude-haiku-5-5":{"costUSD":0.01,"inputTokens":5}}}
`), 0o644)
	board := t.TempDir()
	for range 2 {
		if n, err := Archive(board, []string{filepath.Dir(src)}); err != nil || n != 1 {
			t.Fatalf("archive: %d, %v", n, err)
		}
	}
	got, _ := filepath.Glob(filepath.Join(board, "runs", "*", "run.json"))
	if len(got) != 1 || !strings.HasSuffix(filepath.Dir(got[0]), "20261201-180000-go-1") {
		t.Fatalf("archived %v", got)
	}
	r, _, err := results.Load(filepath.Dir(got[0]))
	if err != nil {
		t.Fatal(err)
	}
	if r.MainModel() != "claude-sonnet-5-5" || len(r.Models) != 2 || r.Models[0].CostUSD != 1.5 {
		t.Errorf("models from logs: %+v", r.Models)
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
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `id="psts-data"`) || !strings.Contains(string(b), "</html>") || !strings.Contains(string(b), "<code>weight_kg</code>") {
		t.Errorf("index.html is missing its data, the release notes, or is cut short")
	}
	for _, want := range []string{`property="og:image" content="` + URL + `/og.png"`, `name="twitter:card"`, `rel="canonical"`, `application/ld+json`, "<noscript>"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("index.html lacks %s", want)
		}
	}
	for f, want := range map[string]string{
		"robots.txt":  "Sitemap: " + URL + "/sitemap.xml",
		"sitemap.xml": "<loc>" + URL + "/</loc>",
		"llms.txt":    "# " + Name,
		"index.md":    "| Rank | Language |",
		"og.png":      "PNG",
	} {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s: lacks %q (%v)", f, want, err)
		}
	}
}
