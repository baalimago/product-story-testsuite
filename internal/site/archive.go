package site

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Archive copies runs into the leaderboard archive at board, so the
// leaderboard keeps every run ever added while results directories, with
// their workspaces and databases, come and go. Each run lands in
// board/runs/<started>-<run>/ as run.json and steps.jsonl, plus
// analysis.json when the run still has its workspace: what its code and
// its agent's work measure, and a cut-down fingerprint of the code at
// every version for comparing runs. Nothing else.
// Runs from before run.json recorded models get them from their agent
// logs. Adding a run again replaces its copy. dirs are results
// directories, or directories holding them one level down.
func Archive(board string, dirs []string) (int, error) {
	var runDirs []string
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, "run.json")); err == nil {
			runDirs = append(runDirs, dir)
			continue
		}
		subs, _ := filepath.Glob(filepath.Join(dir, "*", "run.json"))
		if len(subs) == 0 {
			return 0, fmt.Errorf("%s: no run.json here or one level down", dir)
		}
		for _, s := range subs {
			runDirs = append(runDirs, filepath.Dir(s))
		}
	}
	n := 0
	for _, dir := range runDirs {
		run, _, err := results.Load(dir)
		if err != nil {
			return n, err
		}
		if len(run.Models) == 0 {
			run.Models = analysis.Models(filepath.Join(dir, "logs"))
		}
		dst := filepath.Join(board, "runs", run.Started.UTC().Format("20060102-150405")+"-"+run.Run)
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return n, err
		}
		b, err := json.MarshalIndent(run, "", "  ")
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(filepath.Join(dst, "run.json"), append(b, '\n'), 0o644); err != nil {
			return n, err
		}
		steps, err := os.ReadFile(filepath.Join(dir, "steps.jsonl"))
		if err != nil {
			return n, err
		}
		if err := os.WriteFile(filepath.Join(dst, "steps.jsonl"), steps, 0o644); err != nil {
			return n, err
		}
		var vs []string
		for _, v := range run.Versions {
			vs = append(vs, v.Version)
		}
		a, err := analysis.Load(context.Background(), dir, vs)
		if err != nil {
			return n, fmt.Errorf("analysing %s: %w", dir, err)
		}
		if err := analysis.Save(dst, a); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
