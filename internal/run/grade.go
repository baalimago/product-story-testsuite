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

	// With a database: the snapshot of its data after the round, and the
	// canary records written last, for the next version to check.
	Snapshot string
	Kept     []suite.Record
	// Migrated is what the next version's migration check wrote, if any.
	Migrated map[string]string
}

func (g gradeResult) testsPassed() bool { return g.Setup == "" && g.Summary.Failed == 0 }
func (g gradeResult) passed() bool      { return g.testsPassed() && g.Slow == "" }

// grade copies the workspace, builds it, starts it and runs the hidden tests
// for v, recording a step for each phase. Only harness faults are returned
// as errors; everything the agent caused ends up in the report.
// last marks the version's final round, which is benchmarked even when its
// tests fail.
func (r *runner) grade(ctx context.Context, it *status.Item, v suite.Version, round int, last bool) (res gradeResult, err error) {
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
	// The database starts from the last graded version's data, so a bad
	// round can't spoil the rounds after it. Its data is saved when the
	// round ends (deferred first, so it runs after the service is gone).
	var db *sandbox.Postgres
	if r.cfg.DB {
		if db, err = sandbox.StartPostgres(ctx, r.svcNet, r.snapshot, r.cfg.Database); err != nil {
			phase.Done(false, "database: "+firstLine(err.Error()))
			return res, err
		}
		name := fmt.Sprintf("%s-r%d", v, round)
		defer func() {
			if ctx.Err() == nil {
				path, err := db.Snapshot(context.WithoutCancel(ctx), filepath.Join(r.cfg.Out, "db"), name)
				if err != nil {
					r.board.Feed("psts  database snapshot failed: " + firstLine(err.Error()))
				}
				res.Snapshot = path
			}
			db.Remove()
		}()
	}
	r.watch(nil, "service")
	svc, err := r.host.Start(ctx, r.langImage, dir, r.cfg.Service, map[string]string{"SPEC_VERSION": v.String()}, db)
	if err != nil {
		phase.Done(false, firstLine(err.Error()))
		return res, err
	}
	var test, benched results.Step
	var atTestEnd, dbAtTestEnd sandbox.Usage
	defer func() {
		// The test row holds the service's totals over start and tests; the
		// bench row what the benchmark added on top.
		u := svc.Remove()
		dbEnd := db.Usage()
		r.watch(nil, "")
		res.Usage = u
		if test.Phase == "" {
			return
		}
		if benched.Phase == "" {
			setUsage(&test, u)
			setDBUsage(&test, dbEnd)
			r.step(test)
			return
		}
		setUsage(&test, atTestEnd)
		setDBUsage(&test, dbAtTestEnd)
		r.step(test)
		setUsage(&benched, sandbox.Usage{CPU: u.CPU - atTestEnd.CPU, PeakMem: u.PeakMem, MemTime: u.MemTime - atTestEnd.MemTime})
		setDBUsage(&benched, sandbox.Usage{CPU: dbEnd.CPU - dbAtTestEnd.CPU, PeakMem: dbEnd.PeakMem})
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
	specPath := filepath.Join(r.root.Specs, v.String(), "openapi.yaml")
	env, err := suite.NewEnv(svc.BaseURL, specPath, v)
	if err != nil {
		it.Begin(results.PhaseTest, nil).Done(false, firstLine(err.Error()))
		return res, err
	}
	env.Workspace = dir
	seq := []planned{}
	for _, tc := range tests {
		seq = append(seq, planned{Test: tc})
	}
	if db != nil {
		if seq, err = r.durability(ctx, seq, v, svc, &env, specPath, &res); err != nil {
			it.Begin(results.PhaseTest, nil).Done(false, firstLine(err.Error()))
			return res, err
		}
	}
	var ran, passed atomic.Int64
	phase = it.Begin(results.PhaseTest, func() string {
		n, p := ran.Load(), passed.Load()
		return fmt.Sprintf("%d/%d run · %d passing · %d failing", n, len(seq), p, n-p)
	})
	all := make([]suite.Result, 0, len(seq))
	crashTest := ""
	for _, p := range seq {
		if p.before != nil {
			if err := p.before(); err != nil {
				phase.Done(false, firstLine(err.Error()))
				return res, err
			}
		}
		tc := p.Test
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
	if r.benchAt(v) && (res.testsPassed() || last) && svc.Running() {
		// The benchmark's data doesn't stay: the next round or version starts
		// from what the tests left, so every benchmark meets the same amount.
		if db != nil {
			if err := db.Keep(ctx); err != nil {
				return res, err
			}
		}
		atTestEnd, dbAtTestEnd = svc.Sampler.Usage(), db.Usage()
		benched = r.newStep(v, round, results.PhaseBench, time.Now())
		var err error
		var phase *status.Phase
		var seed bench.SeedData
		benched.Bench, seed, phase, err = r.bench(ctx, it, v, svc, db, env.Header)
		benched.Seconds = time.Since(benched.Started).Seconds()
		benched.SeedSeconds, benched.SeedRequests = seed.Seconds, seed.Requests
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
				res.Report += r.slowReport(v, benched.Bench, seed, slow, svc)
			}
		}
	}
	return res, nil
}

// slowReport is the REPORT.md section for a service that failed the
// benchmark gate.
func (r *runner) slowReport(v suite.Version, rows []results.Bench, seed bench.SeedData, slow []string, svc *sandbox.Container) string {
	c := r.cfg.Bench
	var b strings.Builder
	fmt.Fprintf(&b, "\n## The service is too slow under load\n\n")
	fmt.Fprintf(&b, "Every test passed, then the service was load tested and failed. The service had %s CPUs and %s of memory", r.cfg.Service.CPUs, r.cfg.Service.Memory)
	if r.cfg.DB {
		fmt.Fprintf(&b, ", its database %s CPUs and %s", r.cfg.Database.CPUs, r.cfg.Database.Memory)
	}
	b.WriteString(".\n\n")
	for _, s := range slow {
		fmt.Fprintf(&b, "- %s\n", s)
	}
	fmt.Fprintf(&b, "\n**Loading the data.** On top of what the tests left, data is loaded through the API: %s. %d requests are in flight at once, sent as fast as the service answers, and each may take up to %s. ",
		seedPlan(v, c), seed.Workers, seed.Timeout)
	if len(rows) == 0 {
		fmt.Fprintf(&b, "Loading stopped after %d requests and %.1fs, with %d animals, %d rooms and %d reservations in.\n", seed.Requests, seed.Seconds, seed.Animals, seed.Rooms, seed.Reservations)
	} else {
		fmt.Fprintf(&b, "That took %d requests and %.1fs.", seed.Requests, seed.Seconds)
		if r.cfg.DB {
			b.WriteString(" The database's statistics were then refreshed (`ANALYZE`); it runs with `jit=off`.")
		}
		b.WriteString("\n")
		fmt.Fprintf(&b, "\n**The load.** Each scenario below then ran at %d requests per second for %s after a %s warm-up, and a scenario over the limit ran once more. A request without a response within %s counts as timed out, and at most %g%% of a scenario's requests may time out.\n",
			c.Rate, c.Duration, c.Warmup, c.Timeout, c.MaxTimeoutPct)
		b.WriteString("\n| Scenario | What it does | Requests | Timed out | p50 | p99 |\n|---|---|---|---|---|---|\n")
		for _, row := range rows {
			fmt.Fprintf(&b, "| %s | %s | %d | %d | %s | %s |\n", row.Scenario, bench.Describe(row.Scenario, v),
				row.Requests+row.Dropped, bench.Timeouts(row), msF(row.P50Ms), msF(row.P99Ms))
		}
	}
	b.WriteString("\nMake the slow paths fast enough for this load: look at how data is stored, indexed and locked, not only at single requests.\n")
	if logs := svc.Logs(30); strings.TrimSpace(logs) != "" {
		fmt.Fprintf(&b, "\nThe service's last log lines:\n\n```\n%s\n```\n", logs)
	}
	return b.String()
}

// seedPlan says what the benchmark loads at v.
func seedPlan(v suite.Version, c bench.Config) string {
	parts := []string{fmt.Sprintf("%d animals of %d owners, most of them vaccinated", c.Animals, (c.Animals+3)/4)}
	if v.AtLeast("1.5.0") {
		parts[0] += fmt.Sprintf(", in one import of %d lines", c.Animals)
	}
	if v.AtLeast("1.2.0") {
		parts = append(parts, fmt.Sprintf("%d rooms of 20 cages", max(5, c.Animals/50)))
	}
	if v.AtLeast("3.0.0") {
		parts = append(parts, "heat periods", fmt.Sprintf("%d reservations of 1 to 30 nights in 2030 to 2032, half of them into a named room", 2*c.Animals))
	}
	return strings.Join(parts, "; ")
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

// next is the version after v in this run.
func (r *runner) next(v suite.Version) (suite.Version, bool) {
	for i, s := range r.story {
		if s == v && i+1 < len(r.story) {
			return r.story[i+1], true
		}
	}
	return suite.Version{}, false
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
// header is the tests' login, which the load carries too.
func (r *runner) bench(ctx context.Context, it *status.Item, v suite.Version, svc *sandbox.Container, db *sandbox.Postgres, header map[string]string) ([]results.Bench, bench.SeedData, *status.Phase, error) {
	cfg := r.cfg.Bench
	cfg.Header = header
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
	// Runs in parallel on one host take turns at benchmarking, so one run's
	// load doesn't slow another's numbers.
	unlock, err := benchLock(ctx, func() { r.board.Feed("psts  waiting for another run's benchmark to finish") })
	if err != nil {
		return nil, bench.SeedData{}, phase, err
	}
	defer unlock()
	plan := bench.Plan(v, r.fullBench(v))
	r.board.Feed(fmt.Sprintf("psts  benchmark: %d req/s, %s per scenario (%s)", r.cfg.Bench.Rate, r.cfg.Bench.Duration, strings.Join(plan, ", ")))
	usage := func() (time.Duration, int64) {
		u := svc.Sampler.Usage()
		return u.CPU, u.Mem
	}
	seeded, err := bench.Seed(ctx, svc.BaseURL, v, cfg, func(p bench.Progress) {
		mu.Lock()
		last = p
		mu.Unlock()
	})
	var rows []results.Bench
	var data bench.SeedData
	var failed *bench.SeedError
	if errors.As(err, &failed) {
		data = failed.Data
	} else if seeded != nil {
		data = seeded.Data
		r.board.Feed(fmt.Sprintf("psts  seeded in %.1fs: %d requests", data.Seconds, data.Requests))
	}
	if err == nil && seeded != nil && db != nil {
		seeded.DB = func() (time.Duration, int64) {
			u := db.Usage()
			return u.CPU, u.Mem
		}
	}
	// Statistics are refreshed once the data is in, so every benchmark is
	// planned on the same knowledge, not on when autovacuum got to it.
	if err == nil && seeded != nil && db != nil {
		err = db.Analyze(ctx)
	}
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
		return rows, data, phase, err
	}
	for _, b := range rows {
		r.board.Feed(fmt.Sprintf("psts  %s: p50 %s · p99 %s · %.0f ok/s · %d timed out · %d errors · service CPU %.1fs",
			b.Scenario, msF(b.P50Ms), msF(b.P99Ms), b.RPS, bench.Timeouts(b), b.Errors, b.CPUSeconds))
	}
	return rows, data, phase, nil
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

// planned is a test in the order it runs; before, when set, runs first
// (the restart in the durability checks). Its error is a harness fault.
type planned struct {
	suite.Test
	before func() error
}

// durability adds the checks a service with a database must pass to seq:
// data written before the upgrade (the last version's canary records) is
// still there; data written before a SIGKILL halfway through the tests is
// there after the restart; and records written at the end are kept in res
// for the next version. *env follows the service to its new port.
func (r *runner) durability(ctx context.Context, seq []planned, v suite.Version, svc *sandbox.Container, env **suite.Env, specPath string, res *gradeResult) ([]planned, error) {
	c, err := suite.CanaryAt(v)
	if err != nil {
		return seq, err
	}
	var restartErr error
	var before []suite.Record
	restart := func() error {
		r.board.Feed("psts  killing the service (SIGKILL) and starting it again")
		if err := svc.Restart(ctx); err != nil {
			restartErr = err
			return ctx.Err()
		}
		if err := waitHealthy(ctx, svc.BaseURL, r.cfg.Wait); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			restartErr = fmt.Errorf("no 200 from GET /health within %s of the restart", r.cfg.Wait)
			return nil
		}
		e, err := suite.NewEnv(svc.BaseURL, specPath, v)
		if err != nil {
			return err
		}
		e.Header, e.Workspace = (*env).Header, (*env).Workspace // a login outlives a restart
		*env = e
		return nil
	}
	// One rule for every check, so failures that share a cause also share
	// the explanation in the report.
	const rule = "The service is graded with a Postgres database at $DATABASE_URL. Its workspace is read-only to it and /tmp starts empty, so its data belongs in the database. Whatever the service acknowledged must survive it being killed at any moment (SIGKILL) and started again, and an upgrade to the next version."
	var out []planned
	for len(seq) > 0 && seq[0].Setup {
		out, seq = append(out, seq[0]), seq[1:]
	}
	if m, ok := suite.MigrationTo(v); ok && r.migrated != nil {
		state := r.migrated
		out = append(out, planned{Test: suite.Test{
			ID: m.ID, Since: v.String(), Title: m.Title, Rule: m.Rule,
			Run: func(t *suite.T) { m.After(t, state) },
		}})
	}
	if len(r.kept) > 0 {
		kept := r.kept
		out = append(out, planned{Test: suite.Test{
			ID: "durability/upgrade-keeps-data", Since: v.String(),
			Title: "Data written through the previous version's API is still there after the upgrade",
			Rule:  rule,
			Run:   func(t *suite.T) { c.Check(t, kept) },
		}})
	}
	out = append(out, planned{Test: suite.Test{
		ID: "durability/write-before-restart", Since: v.String(),
		Title: "Records can be written before the service is restarted",
		Rule:  rule,
		Run:   func(t *suite.T) { before = c.Write(t) },
	}})
	half := len(seq) / 2
	out = append(out, seq[:half]...)
	out = append(out, planned{before: restart, Test: suite.Test{
		ID: "durability/restart-keeps-data", Since: v.String(),
		Title: "Data written before the service was killed (SIGKILL) and started again is still there",
		Rule:  rule,
		Run: func(t *suite.T) {
			if restartErr != nil {
				t.Fatalf(nil, "the service answers again after it was killed and started again", "GET /health answers 200", restartErr.Error())
			}
			c.Check(t, before)
		},
	}})
	out = append(out, seq[half:]...)
	out = append(out, planned{Test: suite.Test{
		ID: "durability/write-before-upgrade", Since: v.String(),
		Title: "Records can be written for the next version to read back",
		Rule:  rule,
		Run:   func(t *suite.T) { res.Kept = c.Write(t) },
	}})
	if next, ok := r.next(v); ok {
		if m, ok := suite.MigrationTo(next); ok {
			out = append(out, planned{Test: suite.Test{
				ID: m.ID + "/before", Since: v.String(),
				Title: "Records can be written for the upgrade to " + next.String(),
				Rule:  rule,
				Run:   func(t *suite.T) { res.Migrated = m.Before(t) },
			}})
		}
	}
	return out, nil
}
