package run

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/suite"
)

func TestSummariseFoldsRounds(t *testing.T) {
	steps := []results.Step{
		{Phase: results.PhaseAgent, Round: 0, TokensTotal: 100, Seconds: 10, WorkspaceLines: 50},
		{Phase: results.PhaseBuild, Round: 0, Seconds: 2},
		{Phase: results.PhaseTest, Round: 0, TestsPassed: 3, TestsTotal: 10, PeakMemBytes: 5, ServiceCrashed: true, ServiceExitCode: 101},
		{Phase: results.PhaseAgent, Round: 1, TokensTotal: 40, Seconds: 4, WorkspaceLines: 60},
		{Phase: results.PhaseBuild, Round: 1, Seconds: 1},
		{Phase: results.PhaseTest, Round: 1, OK: true, TestsPassed: 10, TestsTotal: 10, PeakMemBytes: 7},
		{Phase: results.PhaseBench, Round: 1, OK: true, Bench: []results.Bench{{Scenario: "lookup", P99Ms: 4}}},
	}
	got := summarise("1.0.0", steps)
	want := results.Version{
		Version: "1.0.0", Passed: true, FixRounds: 1, FirstTryPassed: 3, FinalPassed: 10, TestsTotal: 10,
		TokensTotal: 140, AgentSeconds: 14, BuildSeconds: 3, WorkspaceLines: 60, ServicePeakMem: 7,
		ServiceCrashes: 1, Bench: []results.Bench{{Scenario: "lookup", P99Ms: 4}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestHarnessResult(t *testing.T) {
	log := "some output\n{\"type\":\"result\",\"total_cost_usd\":1.25,\"num_turns\":42}\n"
	if cost, turns := harnessResult(log); cost != 1.25 || turns != 42 {
		t.Fatalf("got %v %v", cost, turns)
	}
	if cost, turns := harnessResult("no json here"); cost != 0 || turns != 0 {
		t.Fatal("parsed something from plain text")
	}
}

func TestSlowServiceFailsVersion(t *testing.T) {
	slow := []results.Step{
		{Phase: results.PhaseTest, Round: 0, OK: true, TestsPassed: 10, TestsTotal: 10},
		{Phase: results.PhaseBench, Round: 0, OK: false},
	}
	if v := summarise("1.1.0", slow); v.Passed || !v.TooSlow || v.SlowRounds != 1 {
		t.Fatalf("a failed speed gate should fail the version: %+v", v)
	}
	fixed := append(slow,
		results.Step{Phase: results.PhaseTest, Round: 1, OK: true, TestsPassed: 10, TestsTotal: 10},
		results.Step{Phase: results.PhaseBench, Round: 1, OK: true},
	)
	if v := summarise("1.1.0", fixed); !v.Passed || v.TooSlow || v.SlowRounds != 1 || v.FixRounds != 1 {
		t.Fatalf("a fix round that is fast enough should pass: %+v", v)
	}
}

func TestResumeBySession(t *testing.T) {
	out := t.TempDir()
	os.MkdirAll(filepath.Join(out, "agent-state"), 0o755)
	os.WriteFile(filepath.Join(out, "agent-state", "session"), []byte("x"), 0o644)
	for _, c := range []struct {
		session string
		version string
		round   int
		want    bool
	}{
		{SessionRun, "2.0.0", 0, true}, {SessionRun, "1.1.0", 2, true},
		{SessionMajor, "2.0.0", 0, false}, {SessionMajor, "2.0.0", 1, true}, {SessionMajor, "2.1.0", 0, true}, {SessionMajor, "1.1.1", 0, true},
		{SessionVersion, "1.1.0", 0, false}, {SessionVersion, "1.1.0", 1, true},
		{SessionTurn, "1.1.0", 0, false}, {SessionTurn, "1.1.0", 1, false},
	} {
		r := &runner{cfg: Config{Out: out, Session: c.session}}
		r.harness.StateDir = "/psts-state"
		if got := r.resume(suite.MustVersion(c.version), c.round); got != c.want {
			t.Errorf("%s %s round %d: resume %v, want %v", c.session, c.version, c.round, got, c.want)
		}
	}
	empty := &runner{cfg: Config{Out: t.TempDir(), Session: SessionRun}}
	empty.harness.StateDir = "/psts-state"
	if empty.resume(suite.MustVersion("1.1.0"), 1) {
		t.Error("nothing to resume before the first turn")
	}
}

func TestFullBenchAtCheckpoints(t *testing.T) {
	var story []suite.Version
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0", "2.0.0", "2.1.0", "2.2.0", "2.3.0", "3.0.0", "3.1.0"} {
		story = append(story, suite.MustVersion(v))
	}
	r := &runner{story: story}
	var full []string
	for _, v := range story {
		if r.fullBench(v) {
			full = append(full, v.String())
		}
	}
	// Scenarios start at 1.1.0, 1.2.0, 2.2.0 and 3.0.0; 1.4.0 and 2.3.0 end
	// a major; 3.1.0 ends the run.
	want := "1.1.0 1.2.0 1.4.0 2.2.0 2.3.0 3.0.0 3.1.0"
	if got := strings.Join(full, " "); got != want {
		t.Fatalf("full benchmarks at %s, want %s", got, want)
	}
	r.cfg.BenchFull = true
	if !r.fullBench(story[3]) {
		t.Fatal("-bench-full runs everything everywhere")
	}
}
