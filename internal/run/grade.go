package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/bench"
	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/sandbox"
	"github.com/baalimago/product-story-testsuite/internal/status"
	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// gradeResult is the outcome of building, starting and testing a workspace.
type gradeResult struct {
	Summary suite.Summary
	Report  string // Markdown, for REPORT.md
	Setup   string // failed setup step, or ""
	Slow    string // why the benchmark gate failed after the tests passed, or ""
	Usage   sandbox.Usage
}

func (g gradeResult) testsPassed() bool { return g.Setup == "" && g.Summary.Failed == 0 }
func (g gradeResult) passed() bool      { return g.testsPassed() && g.Slow == "" }

// grade copies the workspace, builds it, starts it and runs the hidden tests
// for v, recording a step for each phase. Only harness faults are returned
// as errors; everything the agent caused ends up in the report.
func (r *runner) grade(ctx context.Context, it *status.Item, v suite.Version, round int) (res gradeResult, err error) {
	var report bytes.Buffer
	var phase *status.Phase
	tests := suite.Select(v, nil)
	// setupFailed ends grading at a failed build or start: every test counts
	// as failed, and the report explains the step.
	setupFailed := func(s results.Step, step *sandbox.StepError) (gradeResult, error) {
		phase.Done(false, step.Msg)
		it.Begin(results.PhaseTest, nil).Done(false, fmt.Sprintf("0/%d · %s failed", len(tests), step.Step))
		r.board.Feed(fmt.Sprintf("psts  %s failed: %s", step.Step, step.Msg))
		suite.WriteSetupFailure(&report, v.String(), step.Step, step.Msg, step.Log)
		res.Setup, res.Report = step.Step, report.String()
		res.Summary = suite.Summary{Version: v.String(), Total: len(tests)}
		res.Summary.Failed = res.Summary.Total
		s.Detail = step.Msg
		r.step(s)
		t := r.newStep(v, round, results.PhaseTest, time.Now())
		t.TestsTotal, t.Problems, t.Detail = res.Summary.Total, 1, step.Step+" failed"
		r.step(t)
		return res, nil
	}

	start := time.Now()
	phase = it.Begin(results.PhaseBuild, nil)
	dir, err := sandbox.Copy(r.ws.dir)
	var step *sandbox.StepError
	if errors.As(err, &step) {
		return setupFailed(r.newStep(v, round, results.PhaseBuild, start), step)
	}
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		return res, err
	}
	defer func() {
		_ = sandbox.Chown(context.Background(), r.langImage, dir)
		os.RemoveAll(dir)
	}()
	r.watch(nil, "build")
	u, err := r.host.Build(ctx, r.langImage, dir, r.cfg.Build, r.cfg.BuildTimeout)
	r.watch(nil, "")
	build := r.newStep(v, round, results.PhaseBuild, start)
	setUsage(&build, u)
	if errors.As(err, &step) {
		return setupFailed(build, step)
	}
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		return res, err
	}
	build.OK = true
	r.step(build)
	phase.Done(true, usageLine(u))

	start = time.Now()
	phase = it.Begin(results.PhaseStart, nil)
	r.watch(nil, "service")
	svc, err := r.host.Start(ctx, r.langImage, dir, r.cfg.Service, map[string]string{"SPEC_VERSION": v.String()})
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		return res, err
	}
	var test, benched results.Step
	var atTestEnd sandbox.Usage
	defer func() {
		// The test row holds the service's totals over start and tests; the
		// bench row what the benchmark added on top.
		u := svc.Remove()
		r.watch(nil, "")
		res.Usage = u
		if test.Phase == "" {
			return
		}
		if benched.Phase == "" {
			setUsage(&test, u)
			r.step(test)
			return
		}
		setUsage(&test, atTestEnd)
		r.step(test)
		setUsage(&benched, sandbox.Usage{CPU: u.CPU - atTestEnd.CPU, PeakMem: u.PeakMem, MemTime: u.MemTime - atTestEnd.MemTime})
		r.step(benched)
	}()
	if err := waitHealthy(ctx, svc.BaseURL, r.cfg.Wait); err != nil {
		if ctx.Err() != nil {
			phase.Done(false, "stopped")
			return res, ctx.Err()
		}
		msg := fmt.Sprintf("./start.sh did not answer GET /health with 200 within %s", r.cfg.Wait)
		if !svc.Running() {
			msg = "./start.sh exited before the service answered GET /health"
		}
		return setupFailed(r.newStep(v, round, results.PhaseStart, start), &sandbox.StepError{Step: "start", Msg: msg, Log: svc.Logs(60)})
	}
	started := r.newStep(v, round, results.PhaseStart, start)
	started.OK = true
	r.step(started)
	phase.Done(true, "healthy")

	start = time.Now()
	var ran, passed atomic.Int64
	phase = it.Begin(results.PhaseTest, func() string {
		n, p := ran.Load(), passed.Load()
		return fmt.Sprintf("%d/%d run · %d passing · %d failing", n, len(tests), p, n-p)
	})
	env, err := suite.NewEnv(svc.BaseURL, filepath.Join(r.root.Specs, v.String(), "openapi.yaml"), v)
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		return res, err
	}
	all := make([]suite.Result, 0, len(tests))
	crashTest := ""
	for _, tc := range tests {
		rs := suite.Run(env, []suite.Test{tc})
		all = append(all, rs...)
		ran.Add(1)
		if rs[0].Passed {
			passed.Add(1)
			continue
		}
		r.board.Feed("✗ " + tc.ID + "  " + tc.Title)
		// The first test whose request got no answer is where a crash shows;
		// only then is it worth asking Docker.
		if crashTest == "" && noAnswer(rs[0]) {
			if _, down := svc.Exited(); down {
				crashTest = tc.ID
			}
		}
	}
	res.Summary = suite.Summarise(v, all)
	suite.WriteReport(&report, res.Summary, r.cfg.MaxProblems)
	test = r.newStep(v, round, results.PhaseTest, start)
	test.OK, test.TestsPassed, test.TestsTotal, test.Problems = res.Summary.Failed == 0, res.Summary.Passed, res.Summary.Total, len(res.Summary.Groups)
	crash := ""
	if exit, down := svc.Exited(); down {
		crash = r.crashed(&test, svc, exit, crashTest, fmt.Sprintf("%s-r%d-test", v, round))
		fmt.Fprintf(&report, "\n## The service stopped during the tests\n\n%s.\n\n```\n%s\n```\n", upper(crash), svc.Logs(60))
		test.Detail = crash
	}
	res.Report = report.String()
	detail := fmt.Sprintf("%d/%d passed", res.Summary.Passed, res.Summary.Total)
	if res.Summary.Failed > 0 {
		n := len(res.Summary.Groups)
		detail += fmt.Sprintf(" · %d failing from %d cause%s", res.Summary.Failed, n, plural(n))
	}
	if crash != "" {
		detail += " · " + crash
	}
	phase.Done(res.passed(), detail)
	r.board.Feed("psts  tests: " + detail)

	// Benchmarks gate speed: once the tests pass, a service that times out
	// under load fails the version and gets a fix round. The last round is
	// benchmarked even when tests fail, for the numbers.
	if r.benchAt(v) && (res.testsPassed() || round == r.cfg.Rounds) && svc.Running() {
		atTestEnd = svc.Sampler.Usage()
		benched = r.newStep(v, round, results.PhaseBench, time.Now())
		var err error
		var phase *status.Phase
		benched.Bench, phase, err = r.bench(ctx, it, v, svc)
		benched.Seconds = time.Since(benched.Started).Seconds()
		if err != nil && ctx.Err() != nil {
			return res, ctx.Err()
		}
		slow := bench.Slow(benched.Bench, err, r.cfg.Bench)
		if exit, down := svc.Exited(); down {
			crash := r.crashed(&benched, svc, exit, "", fmt.Sprintf("%s-r%d-bench", v, round))
			r.board.Feed("psts  " + crash)
			slow = append(slow, crash)
		}
		benched.OK = len(slow) == 0
		phase.Done(benched.OK, benchLine(benched.Bench, slow))
		if !benched.OK {
			benched.Detail = "too slow: " + strings.Join(slow, "; ")
			r.board.Feed("psts  " + benched.Detail)
			if res.testsPassed() {
				res.Slow = strings.Join(slow, "; ")
				res.Report = strings.Replace(res.Report, " Nothing to fix.", " The service is too slow under load, though.", 1)
				res.Report += r.slowReport(v, benched.Bench, slow, svc)
			}
		}
	}
	return res, nil
}

// slowReport is the REPORT.md section for a service that failed the
// benchmark gate.
func (r *runner) slowReport(v suite.Version, rows []results.Bench, slow []string, svc *sandbox.Container) string {
	c := r.cfg.Bench
	var b strings.Builder
	fmt.Fprintf(&b, "\n## The service is too slow under load\n\n")
	fmt.Fprintf(&b, "Every test passed, then the service was load tested and failed. %d animals were registered through the API first, then each scenario below ran at %d requests per second for %s after a %s warm-up, and a scenario over the limit ran once more. The service had %s CPUs and %s of memory. A request without a response within %s counts as timed out, and at most %g%% of requests in a scenario may time out.\n\n",
		c.Animals, c.Rate, c.Duration, c.Warmup, r.cfg.Service.CPUs, r.cfg.Service.Memory, c.Timeout, c.MaxTimeoutPct)
	for _, s := range slow {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	if len(rows) > 0 {
		b.WriteString("\n| Scenario | What it does | Requests | Timed out | p50 | p99 |\n|---|---|---|---|---|---|\n")
		for _, row := range rows {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %s | %s |\n", row.Scenario, bench.Describe(row.Scenario),
				row.Requests+row.Dropped, bench.Timeouts(row), msF(row.P50Ms), msF(row.P99Ms))
		}
	}
	b.WriteString("\nMake the slow paths fast enough for this load: look at how data is stored, indexed and locked, not only at single requests.\n")
	if logs := svc.Logs(30); strings.TrimSpace(logs) != "" {
		fmt.Fprintf(&b, "\nThe service's last log lines:\n\n```\n%s\n```\n", logs)
	}
	return b.String()
}

// crashed records that the service died during a phase, keeps its last log
// lines in logs/<name>-crash.log, and describes the crash.
func (r *runner) crashed(s *results.Step, svc *sandbox.Container, exit sandbox.Exit, test, name string) string {
	s.ServiceCrashed, s.ServiceExitCode, s.ServiceOOMKilled, s.CrashTest = true, exit.Code, exit.OOMKilled, test
	_ = os.WriteFile(filepath.Join(r.cfg.Out, "logs", name+"-crash.log"), []byte(svc.Logs(200)), 0o644)
	what := fmt.Sprintf("service crashed (exit %d)", exit.Code)
	if exit.OOMKilled {
		what = "service killed for using more than " + r.cfg.Service.Memory + " memory"
	}
	if test != "" {
		what += " at " + test
	}
	return what
}

// noAnswer says whether a test failed because a request got no response.
func noAnswer(res suite.Result) bool {
	for _, f := range res.Failures {
		if f.Kind == suite.KindTransport {
			return true
		}
	}
	return false
}

func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// benchAt says whether v gets benchmarked.
func (r *runner) benchAt(v suite.Version) bool {
	return r.cfg.Bench.Rate > 0 && len(bench.Applies(v)) > 0
}

// fullBench says whether v runs every scenario on its own, not only the
// mix: where a scenario starts, at the last version of each major line,
// and at the end of the run. That is enough to see which hot path got
// slow, at a fraction of the time.
func (r *runner) fullBench(v suite.Version) bool {
	if r.cfg.BenchFull || bench.Introduces(v) {
		return true
	}
	for i, s := range r.story {
		if s == v {
			return i == len(r.story)-1 || r.story[i+1].Major != v.Major
		}
	}
	return true
}

// bench runs the benchmarks against the started service. The caller ends
// the returned phase, once it knows whether the service was fast enough.
func (r *runner) bench(ctx context.Context, it *status.Item, v suite.Version, svc *sandbox.Container) ([]results.Bench, *status.Phase, error) {
	var mu sync.Mutex
	var last bench.Progress
	phase := it.Begin(results.PhaseBench, func() string {
		mu.Lock()
		p := last
		mu.Unlock()
		switch {
		case p.Scenario == "":
			return ""
		case p.Scenario == "seed":
			return fmt.Sprintf("seeding · %s requests", status.Count(p.Done))
		case !p.Measure:
			return fmt.Sprintf("%s · warming up", p.Scenario)
		}
		return fmt.Sprintf("%s · %s requests · %d errors", p.Scenario, status.Count(p.Done), p.Errors)
	})
	plan := bench.Plan(v, r.fullBench(v))
	r.board.Feed(fmt.Sprintf("psts  benchmark: %d req/s, %s per scenario (%s)", r.cfg.Bench.Rate, r.cfg.Bench.Duration, strings.Join(plan, ", ")))
	usage := func() (time.Duration, int64) {
		u := svc.Sampler.Usage()
		return u.CPU, u.Mem
	}
	seeded, err := bench.Seed(ctx, svc.BaseURL, v, r.cfg.Bench, func(p bench.Progress) {
		mu.Lock()
		last = p
		mu.Unlock()
	})
	var rows []results.Bench
	if err == nil {
		rows, err = seeded.Measure(ctx, plan, usage)
	}
	// One retry: a scenario over the gate runs once more, and the second
	// result counts. A busy host shouldn't fail a version on its own.
	if err == nil && svc.Running() {
		for i, row := range rows {
			if len(bench.Slow([]results.Bench{row}, nil, r.cfg.Bench)) == 0 {
				continue
			}
			r.board.Feed("psts  " + row.Scenario + " too slow, running it once more")
			again, err2 := seeded.Measure(ctx, []string{row.Scenario}, usage)
			if err2 != nil {
				err = err2
				break
			}
			if len(again) == 1 {
				again[0].Retried = true
				rows[i] = again[0]
			}
		}
	}
	if err != nil {
		r.board.Feed("psts  benchmark failed: " + firstLine(err.Error()))
		return rows, phase, err
	}
	for _, b := range rows {
		r.board.Feed(fmt.Sprintf("psts  %s: p50 %s · p99 %s · %.0f ok/s · %d timed out · %d errors · service CPU %.1fs",
			b.Scenario, msF(b.P50Ms), msF(b.P99Ms), b.RPS, bench.Timeouts(b), b.Errors, b.CPUSeconds))
	}
	return rows, phase, nil
}

// benchLine is the bench phase's line on the board.
func benchLine(rows []results.Bench, slow []string) string {
	var parts []string
	for _, b := range rows {
		line := fmt.Sprintf("%s p99 %s", b.Scenario, msF(b.P99Ms))
		if t := bench.Timeouts(b); t > 0 {
			line += fmt.Sprintf(" (%d timed out)", t)
		}
		parts = append(parts, line)
	}
	if len(slow) > 0 {
		parts = append([]string{"too slow"}, parts...)
		if len(rows) == 0 {
			parts = append(parts, firstLine(slow[0]))
		}
	}
	return strings.Join(parts, " · ")
}

func msF(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1fms", v)
	}
	return fmt.Sprintf("%.0fms", v)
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

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
