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
	Usage   sandbox.Usage
}

func (g gradeResult) passed() bool { return g.Setup == "" && g.Summary.Failed == 0 }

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

	// The last round of a version is benchmarked, passing or not: the
	// numbers sit next to the test results, which say how far to trust them.
	if r.benchAt(v) && (res.passed() || round == r.cfg.Rounds) && svc.Running() {
		atTestEnd = svc.Sampler.Usage()
		benched = r.newStep(v, round, results.PhaseBench, time.Now())
		var err error
		benched.Bench, err = r.bench(ctx, it, v, svc)
		benched.Seconds = time.Since(benched.Started).Seconds()
		benched.OK = err == nil
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			benched.Detail = firstLine(err.Error())
		}
		if exit, down := svc.Exited(); down {
			benched.OK = false
			benched.Detail = r.crashed(&benched, svc, exit, "", fmt.Sprintf("%s-r%d-bench", v, round))
			r.board.Feed("psts  " + benched.Detail)
		}
	}
	return res, nil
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

// bench runs the benchmarks against the started service.
func (r *runner) bench(ctx context.Context, it *status.Item, v suite.Version, svc *sandbox.Container) ([]results.Bench, error) {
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
	r.board.Feed(fmt.Sprintf("psts  benchmark: %d req/s, %s per scenario (%s)", r.cfg.Bench.Rate, r.cfg.Bench.Duration, strings.Join(bench.Applies(v), ", ")))
	usage := func() (time.Duration, int64) {
		u := svc.Sampler.Usage()
		return u.CPU, u.Mem
	}
	rows, err := bench.Run(ctx, svc.BaseURL, v, r.cfg.Bench, usage, func(p bench.Progress) {
		mu.Lock()
		last = p
		mu.Unlock()
	})
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		r.board.Feed("psts  benchmark failed: " + firstLine(err.Error()))
		return rows, err
	}
	var parts []string
	for _, b := range rows {
		line := fmt.Sprintf("%s p99 %s", b.Scenario, msF(b.P99Ms))
		if b.Errors > 0 {
			line += fmt.Sprintf(" (%d errors)", b.Errors)
		}
		parts = append(parts, line)
		r.board.Feed(fmt.Sprintf("psts  %s: p50 %s · p99 %s · %.0f ok/s · %d errors · service CPU %.1fs",
			b.Scenario, msF(b.P50Ms), msF(b.P99Ms), b.RPS, b.Errors, b.CPUSeconds))
	}
	phase.Done(true, strings.Join(parts, " · "))
	return rows, nil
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
