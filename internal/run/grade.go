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
// for v. Only harness faults are returned as errors; everything the agent
// caused ends up in the report.
func (r *runner) grade(ctx context.Context, v suite.Version) (res gradeResult, err error) {
	var report bytes.Buffer
	setupFailed := func(step, msg, log string) (gradeResult, error) {
		suite.WriteSetupFailure(&report, v.String(), step, msg, log)
		res.Setup, res.Report = step, report.String()
		res.Summary = suite.Summary{Version: v.String(), Total: len(suite.Select(v, nil))}
		res.Summary.Failed = res.Summary.Total
		return res, nil
	}

	r.status.Phase(v.String()+"  build", r.probe)
	dir, err := sandbox.Copy(r.ws.dir)
	var step *sandbox.StepError
	if errors.As(err, &step) {
		r.status.Done(false, step.Msg)
		return setupFailed(step.Step, step.Msg, step.Log)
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
	if errors.As(err, &step) {
		r.status.Done(false, step.Msg)
		return setupFailed(step.Step, step.Msg, step.Log)
	}
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	r.status.Done(true, usageLine(u))

	r.status.Phase(v.String()+"  start", r.probe)
	svc, err := r.host.Start(ctx, r.langImage, dir, r.cfg.Service, map[string]string{"SPEC_VERSION": v.String()})
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	defer func() { res.Usage = svc.Remove() }()
	if err := waitHealthy(ctx, svc.BaseURL, r.cfg.Wait); err != nil {
		if ctx.Err() != nil {
			r.status.Done(false, "stopped")
			return res, ctx.Err()
		}
		msg := fmt.Sprintf("./start.sh did not answer GET /health with 200 within %s", r.cfg.Wait)
		if !svc.Running() {
			msg = "./start.sh exited before the service answered GET /health"
		}
		r.status.Done(false, msg)
		return setupFailed("start", msg, svc.Logs(60))
	}
	r.status.Done(true, "healthy")

	r.status.Phase(v.String()+"  test", r.probe)
	env, err := suite.NewEnv(svc.BaseURL, filepath.Join(r.root.Specs, v.String(), "openapi.yaml"), v)
	if err != nil {
		r.status.Done(false, err.Error())
		return res, err
	}
	res.Summary = suite.Summarise(v, suite.Run(env, suite.Select(v, nil)))
	suite.WriteReport(&report, res.Summary, r.cfg.MaxProblems)
	if !svc.Running() {
		fmt.Fprintf(&report, "\n## The service stopped during the tests\n\n```\n%s\n```\n", svc.Logs(60))
	}
	res.Report = report.String()
	detail := fmt.Sprintf("%d/%d passed", res.Summary.Passed, res.Summary.Total)
	if n := len(res.Summary.Groups); n > 0 {
		detail += fmt.Sprintf(", %d problem%s", n, plural(n))
	}
	r.status.Done(res.passed(), detail+"  "+usageLine(svc.Sampler.Usage()))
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
