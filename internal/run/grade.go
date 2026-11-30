package run

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/sandbox"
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
func (r *runner) grade(ctx context.Context, v suite.Version, round int) (res gradeResult, err error) {
	var report bytes.Buffer
	// setupFailed ends grading at a failed build or start: every test counts
	// as failed, and the report explains the step.
	setupFailed := func(s results.Step, step *sandbox.StepError) (gradeResult, error) {
		r.status.Done(false, step.Msg)
		suite.WriteSetupFailure(&report, v.String(), step.Step, step.Msg, step.Log)
		res.Setup, res.Report = step.Step, report.String()
		res.Summary = suite.Summary{Version: v.String(), Total: len(suite.Select(v, nil))}
		res.Summary.Failed = res.Summary.Total
		s.Detail = step.Msg
		r.step(s)
		t := r.newStep(v, round, results.PhaseTest, time.Now())
		t.TestsTotal, t.Problems, t.Detail = res.Summary.Total, 1, step.Step+" failed"
		r.step(t)
		return res, nil
	}

	start := time.Now()
	r.status.Phase(v.String()+"  build", r.probe)
	dir, err := sandbox.Copy(r.ws.dir)
	var step *sandbox.StepError
	if errors.As(err, &step) {
		return setupFailed(r.newStep(v, round, results.PhaseBuild, start), step)
	}
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	defer func() {
		_ = sandbox.Chown(context.Background(), r.langImage, dir)
		os.RemoveAll(dir)
	}()
	u, err := r.host.Build(ctx, r.langImage, dir, r.cfg.BuildTimeout)
	build := r.newStep(v, round, results.PhaseBuild, start)
	setUsage(&build, u)
	if errors.As(err, &step) {
		return setupFailed(build, step)
	}
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	build.OK = true
	r.step(build)
	r.status.Done(true, usageLine(u))

	start = time.Now()
	r.status.Phase(v.String()+"  start", r.probe)
	svc, err := r.host.Start(ctx, r.langImage, dir, r.cfg.Service, map[string]string{"SPEC_VERSION": v.String()})
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	var test results.Step
	defer func() {
		// The test row holds the service's totals over start and tests.
		u := svc.Remove()
		res.Usage = u
		if test.Phase != "" {
			setUsage(&test, u)
			r.step(test)
		}
	}()
	if err := waitHealthy(ctx, svc.BaseURL, r.cfg.Wait); err != nil {
		if ctx.Err() != nil {
			r.status.Done(false, "stopped")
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
	r.status.Done(true, "healthy")

	start = time.Now()
	r.status.Phase(v.String()+"  test", r.probe)
	env, err := suite.NewEnv(svc.BaseURL, filepath.Join(r.root.Specs, v.String(), "openapi.yaml"), v)
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	res.Summary = suite.Summarise(v, suite.Run(env, suite.Select(v, nil)))
	suite.WriteReport(&report, res.Summary, r.cfg.MaxProblems)
	test = r.newStep(v, round, results.PhaseTest, start)
	test.OK, test.TestsPassed, test.TestsTotal, test.Problems = res.Summary.Failed == 0, res.Summary.Passed, res.Summary.Total, len(res.Summary.Groups)
	if !svc.Running() {
		fmt.Fprintf(&report, "\n## The service stopped during the tests\n\n```\n%s\n```\n", svc.Logs(60))
		test.Detail = "service stopped during the tests"
	}
	res.Report = report.String()
	detail := fmt.Sprintf("%d/%d passed", res.Summary.Passed, res.Summary.Total)
	if n := len(res.Summary.Groups); n > 0 {
		detail += fmt.Sprintf(", %d problem%s", n, plural(n))
	}
	r.status.Done(res.passed(), detail)
	return res, nil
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
