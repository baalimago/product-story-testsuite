// Package run is a whole graded run: one language, one harness, every spec
// version in turn. For each version the agent gets the spec and the task,
// the result is built, started and tested, and failures go back to the agent
// for a limited number of fix rounds. Everything is recorded under the
// output directory.
package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/app"
	"github.com/baalimago/product-story-testsuite/internal/harness"
	"github.com/baalimago/product-story-testsuite/internal/meter"
	"github.com/baalimago/product-story-testsuite/internal/sandbox"
	"github.com/baalimago/product-story-testsuite/internal/status"
	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// Root is where the suite's inputs live.
type Root struct {
	Specs, Languages, Harnesses, Prompts string
}

// RootAt is the standard layout under dir.
func RootAt(dir string) Root {
	return Root{
		Specs:     filepath.Join(dir, "specs"),
		Languages: filepath.Join(dir, "languages"),
		Harnesses: filepath.Join(dir, "harnesses"),
		Prompts:   filepath.Join(dir, "prompts"),
	}
}

// Config is one run.
type Config struct {
	Root         Root
	Language     string
	Harness      string
	Model        string
	Auth         string // harness auth mode; "" = first with a credential on the host
	Prompt       string // prompts version; "" = latest
	From, To     string // spec versions; "" = first, and newest with tests
	Rounds       int    // fix rounds per version
	MaxTokens    int64  // stop-loss; 0 = none
	Out          string // results directory
	Agent        sandbox.Limits
	AgentTimeout time.Duration
	Service      sandbox.Limits
	BuildTimeout time.Duration
	Wait         time.Duration
	MaxProblems  int
}

// Stop reasons.
var (
	ErrBudget  = errors.New("token budget spent")
	ErrNotPass = errors.New("not every version passes")
)

type runner struct {
	cfg    Config
	root   Root
	status *status.Printer
	host   sandbox.Host
	meter  *meter.Meter
	ws     *workspace

	lang       sandbox.Language
	harness    harness.Harness
	auth       harness.Auth
	prompts    Prompts
	langPrompt string
	langImage  string
	agentImage string

	mu      sync.Mutex
	current *sandbox.Container

	steps *os.File
	rec   Record
}

// Record is run.json.
type Record struct {
	PSTS           string            `json:"psts"`
	Language       string            `json:"language"`
	Harness        string            `json:"harness"`
	HarnessVersion string            `json:"harness_version"`
	Model          string            `json:"model,omitempty"`
	Auth           string            `json:"auth"`
	Prompts        string            `json:"prompts"`
	Images         map[string]string `json:"images"`
	MaxTokens      int64             `json:"max_tokens,omitempty"`
	Rounds         int               `json:"rounds"`
	AgentLimits    sandbox.Limits    `json:"agent_limits"`
	ServiceLimits  sandbox.Limits    `json:"service_limits"`
	Started        time.Time         `json:"started"`
	Ended          time.Time         `json:"ended"`
	Stopped        string            `json:"stopped,omitempty"`
	Tokens         meter.Tokens      `json:"tokens"`
	ModelCalls     int64             `json:"model_calls"`
	AgentCPU       float64           `json:"agent_cpu_seconds"`
	Versions       []VersionRecord   `json:"versions"`
}

// VersionRecord is how one spec version went.
type VersionRecord struct {
	Version      string       `json:"version"`
	Passed       bool         `json:"passed"`
	FixRounds    int          `json:"fix_rounds"`
	FirstPassed  int          `json:"first_try_passed"`
	FinalPassed  int          `json:"final_passed"`
	Total        int          `json:"total"`
	Tokens       meter.Tokens `json:"tokens"`
	AgentSeconds float64      `json:"agent_seconds"`
}

// Step is one line of steps.jsonl.
type Step struct {
	Version string       `json:"version"`
	Round   int          `json:"round"`
	Phase   string       `json:"phase"`
	OK      bool         `json:"ok"`
	Seconds float64      `json:"seconds"`
	Tokens  meter.Tokens `json:"tokens"`
	CPU     float64      `json:"cpu_seconds"`
	PeakMem int64        `json:"peak_mem_bytes"`
	MemGiBs float64      `json:"mem_gib_seconds"`
	Passed  int          `json:"passed,omitempty"`
	Total   int          `json:"total,omitempty"`
	Detail  string       `json:"detail,omitempty"`
}

// Run executes the whole run, printing progress to out. It returns
// ErrBudget when the stop-loss fired and ErrNotPass when a version still
// fails after its fix rounds.
func Run(ctx context.Context, cfg Config, out *status.Printer) error {
	r := &runner{cfg: cfg, root: cfg.Root, status: out}
	if err := r.load(ctx); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if err := r.setup(ctx, cancel); err != nil {
		return err
	}
	defer r.meter.Close()
	defer r.steps.Close()

	err := r.versions(ctx)
	if cause := context.Cause(ctx); errors.Is(cause, ErrBudget) {
		err = ErrBudget
	}
	r.finish(err)
	return err
}

func (r *runner) load(ctx context.Context) error {
	var err error
	if r.lang, err = sandbox.LoadLanguage(r.root.Languages, r.cfg.Language); err != nil {
		return err
	}
	if b, err := os.ReadFile(filepath.Join(r.lang.Dir, "prompt.md")); err == nil {
		r.langPrompt = strings.TrimSpace(string(b))
	}
	if r.harness, err = harness.Load(r.root.Harnesses, r.cfg.Harness); err != nil {
		return err
	}
	if r.prompts, err = LoadPrompts(r.root.Prompts, r.cfg.Prompt); err != nil {
		return err
	}
	return nil
}

func (r *runner) setup(ctx context.Context, cancel context.CancelCauseFunc) error {
	auth, key, err := r.harness.PickAuth(r.cfg.Auth)
	if err != nil {
		return err
	}
	r.auth = auth
	if err := os.MkdirAll(filepath.Join(r.cfg.Out, "reports"), 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(r.cfg.Out, "logs"), 0o755); err != nil {
		return err
	}

	r.status.Phase("images", nil)
	if err := r.lang.BuildImage(ctx); err != nil {
		r.status.Done(false, "")
		return err
	}
	if err := r.harness.BuildImage(ctx, r.lang.Name, r.lang.Image); err != nil {
		r.status.Done(false, "")
		return err
	}
	r.langImage, r.agentImage = r.lang.Image, r.harness.Image(r.lang.Name)
	r.rec = Record{
		PSTS: app.Version, Language: r.lang.Name, Harness: r.harness.Name, Model: r.cfg.Model,
		Prompts: r.prompts.Version, MaxTokens: r.cfg.MaxTokens, Rounds: r.cfg.Rounds,
		AgentLimits: r.cfg.Agent, ServiceLimits: r.cfg.Service, Started: time.Now().UTC(),
		Images: map[string]string{
			r.langImage:  sandbox.ImageID(ctx, r.langImage),
			r.agentImage: sandbox.ImageID(ctx, r.agentImage),
		},
		HarnessVersion: r.harnessVersion(ctx),
		Auth:           r.auth.Name,
	}
	r.status.Done(true, r.agentImage+"  "+r.rec.HarnessVersion)

	gw, err := sandbox.Gateway(ctx)
	if err != nil {
		return err
	}
	callLog, err := os.Create(filepath.Join(r.cfg.Out, "model-calls.jsonl"))
	if err != nil {
		return err
	}
	r.meter, err = meter.Start(gw+":0", meter.Config{
		Upstream: r.harness.Upstream, KeyHeader: auth.Header, Key: key,
		MaxTokens: r.cfg.MaxTokens, Log: callLog,
		OnLimit: func() { cancel(ErrBudget) },
	})
	if err != nil {
		return err
	}
	if r.steps, err = os.Create(filepath.Join(r.cfg.Out, "steps.jsonl")); err != nil {
		return err
	}
	r.host = sandbox.Host{User: sandbox.CurrentUser(), Watch: r.watch}
	r.ws, err = newWorkspace(ctx, filepath.Join(r.cfg.Out, "workspace"))
	return err
}

func (r *runner) harnessVersion(ctx context.Context) string {
	if len(r.harness.VersionCommand) == 0 {
		return ""
	}
	args := append([]string{"run", "--rm", "--user", sandbox.CurrentUser(), "-e", "HOME=/tmp/home", r.harness.Image(r.lang.Name)}, r.harness.VersionCommand...)
	out, err := exec.CommandContext(ctx, "docker", args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// versions runs every spec version in turn.
func (r *runner) versions(ctx context.Context) error {
	from, to := suite.Version{}, suite.Version{Major: 1 << 30}
	if latest, ok := suite.Latest(); ok {
		to = latest
	}
	var err error
	if r.cfg.From != "" {
		if from, err = suite.ParseVersion(r.cfg.From); err != nil {
			return fmt.Errorf("-from: %w", err)
		}
	}
	if r.cfg.To != "" {
		if to, err = suite.ParseVersion(r.cfg.To); err != nil {
			return fmt.Errorf("-to: %w", err)
		}
	}
	vs, err := specVersions(r.root.Specs, from, to)
	if err != nil {
		return err
	}
	if len(vs) == 0 {
		return fmt.Errorf("no spec versions between %s and %s", from, to)
	}
	allPassed := true
	for i, v := range vs {
		prev := ""
		if i > 0 {
			prev = vs[i-1].String()
		}
		vr, err := r.version(ctx, v, prev)
		r.rec.Versions = append(r.rec.Versions, vr)
		if err != nil {
			return err
		}
		allPassed = allPassed && vr.Passed
	}
	if !allPassed {
		return ErrNotPass
	}
	return nil
}

// version takes the agent through one spec version: the task, then fix
// rounds while tests fail.
func (r *runner) version(ctx context.Context, v suite.Version, prev string) (vr VersionRecord, err error) {
	vr.Version = v.String()
	tokensBefore, _ := r.meter.Total()
	defer func() {
		after, _ := r.meter.Total()
		vr.Tokens = sub(after, tokensBefore)
	}()
	data := PromptData{
		Version: v.String(), PreviousVersion: prev, First: prev == "",
		Language: r.lang.Name, LanguagePrompt: r.langPrompt, Rounds: r.cfg.Rounds,
	}
	task, err := r.prompts.Task(data)
	if err != nil {
		return vr, err
	}
	if err := r.ws.putSpec(r.root.Specs, v); err != nil {
		return vr, err
	}
	r.ws.remove("REPORT.md")
	if err := r.ws.write("TASK.md", task); err != nil {
		return vr, err
	}
	if err := r.ws.commit(ctx, "psts: spec "+v.String()); err != nil {
		return vr, err
	}

	prompt := task
	for round := 0; ; round++ {
		label := v.String() + "  agent"
		if round > 0 {
			label = fmt.Sprintf("%s  fix %d/%d", v, round, r.cfg.Rounds)
		}
		secs, err := r.agent(ctx, v, round, label, prompt)
		vr.AgentSeconds += secs
		if err != nil {
			return vr, err
		}
		g, err := r.grade(ctx, v)
		if err != nil {
			return vr, err
		}
		name := fmt.Sprintf("%s-r%d", v, round)
		_ = os.WriteFile(filepath.Join(r.cfg.Out, "reports", name+".md"), []byte(g.Report), 0o644)
		if b, err := json.MarshalIndent(g.Summary, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(r.cfg.Out, "reports", name+".json"), b, 0o644)
		}
		r.step(Step{
			Version: v.String(), Round: round, Phase: "test", OK: g.passed(),
			Passed: g.Summary.Passed, Total: g.Summary.Total, Detail: g.Setup,
			CPU: g.Usage.CPU.Seconds(), PeakMem: g.Usage.PeakMem, MemGiBs: g.Usage.MemTime,
		})
		if round == 0 {
			vr.FirstPassed = g.Summary.Passed
		}
		vr.FinalPassed, vr.Total, vr.FixRounds, vr.Passed = g.Summary.Passed, g.Summary.Total, round, g.passed()
		if g.passed() || round == r.cfg.Rounds {
			return vr, nil
		}

		data.Round = round + 1
		if prompt, err = r.prompts.Fix(data); err != nil {
			return vr, err
		}
		if err := r.ws.write("REPORT.md", g.Report); err != nil {
			return vr, err
		}
		if err := r.ws.commit(ctx, fmt.Sprintf("psts: report %s round %d", v, round)); err != nil {
			return vr, err
		}
	}
}

// agent runs the harness once in a fresh container on the workspace.
func (r *runner) agent(ctx context.Context, v suite.Version, round int, label, prompt string) (float64, error) {
	start := time.Now()
	before, _ := r.meter.Total()
	r.status.Phase(label, r.probe)
	env := map[string]string{
		"HOME":               "/tmp/home",
		r.harness.BaseURLEnv: r.meter.URL(),
		r.auth.Env:           "psts-dummy-key",
	}
	for k, val := range r.harness.Env {
		env[k] = val
	}
	c, err := sandbox.Run(ctx, sandbox.RunOpts{
		Image: r.agentImage, Workspace: r.ws.dir, Cmd: r.harness.Argv(prompt, r.cfg.Model),
		Env: env, User: sandbox.CurrentUser(), CPUs: r.cfg.Agent.CPUs, Memory: r.cfg.Agent.Memory,
	})
	if err != nil {
		r.status.Done(false, "")
		return 0, err
	}
	r.watch(c)
	actx, cancel := context.WithTimeout(ctx, r.cfg.AgentTimeout)
	code, werr := c.Wait(actx)
	cancel()
	logName := fmt.Sprintf("%s-r%d-agent.log", v, round)
	_ = os.WriteFile(filepath.Join(r.cfg.Out, "logs", logName), []byte(c.Logs(1_000_000)), 0o644)
	u := c.Remove()
	r.watch(nil)

	after, calls := r.meter.Total()
	delta := sub(after, before)
	ok := werr == nil && code == 0
	detail := fmt.Sprintf("%s tok  %s", status.Count(delta.Total()), usageLine(u))
	switch {
	case errors.Is(context.Cause(ctx), ErrBudget):
		detail = "stop-loss: token budget spent  " + detail
	case ctx.Err() != nil:
		detail = "interrupted  " + detail
	case werr != nil:
		detail = fmt.Sprintf("timed out after %s  %s", r.cfg.AgentTimeout, detail)
	case code != 0:
		detail = fmt.Sprintf("exit %d  %s", code, detail)
	}
	r.status.Done(ok, detail)
	took := time.Since(start).Seconds()
	r.rec.AgentCPU += u.CPU.Seconds()
	r.step(Step{
		Version: v.String(), Round: round, Phase: "agent", OK: ok, Seconds: took, Tokens: delta,
		CPU: u.CPU.Seconds(), PeakMem: u.PeakMem, MemGiBs: u.MemTime, Detail: fmt.Sprintf("exit %d, %d model calls so far", code, calls),
	})
	if ctx.Err() != nil {
		return took, context.Cause(ctx)
	}
	if err := r.ws.commit(ctx, fmt.Sprintf("agent: %s round %d", v, round)); err != nil {
		return took, err
	}
	return took, nil
}

func (r *runner) watch(c *sandbox.Container) {
	r.mu.Lock()
	r.current = c
	r.mu.Unlock()
}

// probe is the live part of the status line: tokens so far, and the CPU and
// memory of whatever container is running now.
func (r *runner) probe() string {
	t, _ := r.meter.Total()
	s := fmt.Sprintf("│ %s tok (%s in · %s out · %s cache)",
		status.Count(t.Total()), status.Count(t.Input), status.Count(t.Output), status.Count(t.CacheRead+t.CacheWrite))
	if r.cfg.MaxTokens > 0 {
		s += fmt.Sprintf(" %d%%", t.Total()*100/r.cfg.MaxTokens)
	}
	r.mu.Lock()
	c := r.current
	r.mu.Unlock()
	if c != nil {
		u := c.Sampler.Usage()
		if u.Available {
			s += fmt.Sprintf(" │ cpu %s · mem %s/%s", status.Duration(u.CPU), status.Bytes(u.Mem), status.Bytes(u.PeakMem))
		}
	}
	return s
}

func usageLine(u sandbox.Usage) string {
	if !u.Available {
		return ""
	}
	return fmt.Sprintf("cpu %s  peak %s", status.Duration(u.CPU), status.Bytes(u.PeakMem))
}

func (r *runner) step(s Step) {
	b, _ := json.Marshal(s)
	fmt.Fprintf(r.steps, "%s\n", b)
}

// finish writes run.json and prints the summary.
func (r *runner) finish(err error) {
	r.rec.Ended = time.Now().UTC()
	r.rec.Tokens, r.rec.ModelCalls = r.meter.Total()
	switch {
	case errors.Is(err, ErrBudget):
		r.rec.Stopped = "token budget spent"
	case err != nil && !errors.Is(err, ErrNotPass):
		r.rec.Stopped = err.Error()
	}
	if b, jerr := json.MarshalIndent(r.rec, "", "  "); jerr == nil {
		_ = os.WriteFile(filepath.Join(r.cfg.Out, "run.json"), b, 0o644)
	}
	r.status.Println("")
	writeSummary(r.status, r.rec, r.status.Elapsed(), r.cfg.Out)
}

func writeSummary(p *status.Printer, rec Record, took time.Duration, out string) {
	passed := 0
	for _, v := range rec.Versions {
		how := "fails"
		switch {
		case v.Passed && v.FixRounds == 0:
			how = "passes first try"
		case v.Passed:
			how = fmt.Sprintf("passes after %d fix round%s", v.FixRounds, plural(v.FixRounds))
		}
		if v.Passed {
			passed++
		}
		p.Println(fmt.Sprintf("  %-7s %-28s %3d/%-3d  first try %3d/%-3d  %7s tok", v.Version, how,
			v.FinalPassed, v.Total, v.FirstPassed, v.Total, status.Count(v.Tokens.Total())))
	}
	line := fmt.Sprintf("%d of %d versions pass in %s · %s tokens over %d calls · agent cpu %s",
		passed, len(rec.Versions), status.Duration(took), status.Count(rec.Tokens.Total()), rec.ModelCalls,
		status.Duration(time.Duration(rec.AgentCPU*float64(time.Second))))
	if rec.Stopped != "" {
		line = "Stopped: " + rec.Stopped + ". " + line
	}
	p.Println(line)
	p.Println("Results: " + out)
}

func sub(a, b meter.Tokens) meter.Tokens {
	return meter.Tokens{
		Input: a.Input - b.Input, Output: a.Output - b.Output,
		CacheWrite: a.CacheWrite - b.CacheWrite, CacheRead: a.CacheRead - b.CacheRead,
	}
}
