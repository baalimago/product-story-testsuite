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
	"github.com/baalimago/product-story-testsuite/internal/results"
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
	langImage  string
	langName   string // how the task names the language, e.g. "Go 1.27"
	agentImage string

	mu      sync.Mutex
	current *sandbox.Container

	stepsFile *os.File
	steps     []results.Step
	rec       results.Run
}

// Run executes the whole run, printing progress to out. It returns
// ErrBudget when the stop-loss fired and ErrNotPass when a version still
// fails after its fix rounds.
func Run(ctx context.Context, cfg Config, out *status.Printer) error {
	r := &runner{cfg: cfg, root: cfg.Root, status: out}
	if err := r.load(); err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if err := r.setup(ctx, cancel); err != nil {
		return err
	}
	defer r.meter.Close()
	defer r.stepsFile.Close()

	err := r.versions(ctx)
	if cause := context.Cause(ctx); errors.Is(cause, ErrBudget) {
		err = ErrBudget
	}
	r.finish(err)
	return err
}

func (r *runner) load() error {
	var err error
	if r.lang, err = sandbox.LoadLanguage(r.root.Languages, r.cfg.Language); err != nil {
		return err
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
	for _, d := range []string{"reports", "logs"} {
		if err := os.MkdirAll(filepath.Join(r.cfg.Out, d), 0o755); err != nil {
			return err
		}
	}

	r.status.Phase("docker images", nil)
	if err := r.lang.BuildImage(ctx); err != nil {
		r.status.Done(false, "")
		return err
	}
	if err := r.harness.BuildImage(ctx, r.lang.Name, r.lang.Image); err != nil {
		r.status.Done(false, "")
		return err
	}
	r.langImage, r.agentImage = r.lang.Image, r.harness.Image(r.lang.Name)
	if r.langName = sandbox.Label(ctx, r.langImage, "psts.language"); r.langName == "" {
		r.langName = r.lang.Name
	}
	r.rec = results.Run{
		Schema: results.Schema, Run: filepath.Base(r.cfg.Out), PSTS: app.Version,
		Language: r.lang.Name, LanguageName: r.langName, Harness: r.harness.Name,
		HarnessVersion: r.harnessVersion(ctx), Model: r.cfg.Model, Auth: r.auth.Name,
		Prompts: r.prompts.Version, MaxTokens: r.cfg.MaxTokens, Rounds: r.cfg.Rounds,
		AgentCPUs: r.cfg.Agent.CPUs, AgentMemory: r.cfg.Agent.Memory,
		ServiceCPUs: r.cfg.Service.CPUs, ServiceMemory: r.cfg.Service.Memory,
		Started: time.Now().UTC(),
		Images: map[string]string{
			r.langImage:  sandbox.ImageID(ctx, r.langImage),
			r.agentImage: sandbox.ImageID(ctx, r.agentImage),
		},
	}
	r.status.Done(true, "built "+r.langImage+" and "+r.agentImage+" ("+r.rec.HarnessVersion+")")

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
	if r.stepsFile, err = os.Create(filepath.Join(r.cfg.Out, "steps.jsonl")); err != nil {
		return err
	}
	r.host = sandbox.Host{Watch: r.watch}
	r.ws, err = newWorkspace(ctx, filepath.Join(r.cfg.Out, "workspace"))
	return err
}

func (r *runner) harnessVersion(ctx context.Context) string {
	if len(r.harness.VersionCommand) == 0 {
		return ""
	}
	args := append([]string{"run", "--rm", r.harness.Image(r.lang.Name)}, r.harness.VersionCommand...)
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
func (r *runner) version(ctx context.Context, v suite.Version, prev string) (results.Version, error) {
	first := len(r.steps)
	summary := func() results.Version { return summarise(v.String(), r.steps[first:]) }
	data := PromptData{
		Version: v.String(), PreviousVersion: prev, First: prev == "",
		Language: r.langName, Rounds: r.cfg.Rounds,
	}
	task, err := r.prompts.Task(data)
	if err != nil {
		return summary(), err
	}
	if err := r.ws.putSpec(r.root.Specs, v); err != nil {
		return summary(), err
	}
	r.ws.remove("REPORT.md")
	if err := r.ws.write("TASK.md", task); err != nil {
		return summary(), err
	}
	if err := r.ws.commit(ctx, "psts: spec "+v.String()); err != nil {
		return summary(), err
	}

	prompt := task
	for round := 0; ; round++ {
		label := v.String() + "  agent"
		if round > 0 {
			label = fmt.Sprintf("%s  fix %d/%d", v, round, r.cfg.Rounds)
		}
		if err := r.agent(ctx, v, round, label, prompt); err != nil {
			return summary(), err
		}
		g, err := r.grade(ctx, v, round)
		if err != nil {
			return summary(), err
		}
		name := fmt.Sprintf("%s-r%d", v, round)
		_ = os.WriteFile(filepath.Join(r.cfg.Out, "reports", name+".md"), []byte(g.Report), 0o644)
		if b, err := json.MarshalIndent(g.Summary, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(r.cfg.Out, "reports", name+".json"), b, 0o644)
		}
		if g.passed() || round == r.cfg.Rounds {
			return summary(), nil
		}

		data.Round = round + 1
		if prompt, err = r.prompts.Fix(data); err != nil {
			return summary(), err
		}
		if err := r.ws.write("REPORT.md", g.Report); err != nil {
			return summary(), err
		}
		if err := r.ws.commit(ctx, fmt.Sprintf("psts: report %s round %d", v, round)); err != nil {
			return summary(), err
		}
	}
}

// agent runs the harness once in a fresh container on the workspace.
func (r *runner) agent(ctx context.Context, v suite.Version, round int, label, prompt string) error {
	start := time.Now()
	before, callsBefore := r.meter.Total()
	r.status.Phase(label, r.probe)
	env := map[string]string{
		r.harness.BaseURLEnv: r.meter.URL(),
		r.auth.Env:           "psts-dummy-key",
	}
	for k, val := range r.harness.Env {
		env[k] = val
	}
	c, err := sandbox.Run(ctx, sandbox.RunOpts{
		Image: r.agentImage, Workspace: r.ws.dir, Cmd: r.harness.Argv(prompt, r.cfg.Model),
		Env: env, CPUs: r.cfg.Agent.CPUs, Memory: r.cfg.Agent.Memory,
	})
	if err != nil {
		r.status.Done(false, "")
		return err
	}
	r.watch(c)
	actx, cancel := context.WithTimeout(ctx, r.cfg.AgentTimeout)
	code, werr := c.Wait(actx)
	cancel()
	log := c.Logs(1_000_000)
	_ = os.WriteFile(filepath.Join(r.cfg.Out, "logs", fmt.Sprintf("%s-r%d-agent.log", v, round)), []byte(log), 0o644)
	u := c.Remove()
	r.watch(nil)

	after, calls := r.meter.Total()
	delta := sub(after, before)
	ok := werr == nil && code == 0
	detail := fmt.Sprintf("%s tok  %s", status.Count(delta.Total()), usageLine(u))
	why := ""
	switch {
	case errors.Is(context.Cause(ctx), ErrBudget):
		why = "stop-loss: token budget spent"
	case ctx.Err() != nil:
		why = "interrupted"
	case werr != nil:
		why = fmt.Sprintf("timed out after %s", r.cfg.AgentTimeout)
	case code != 0:
		why = fmt.Sprintf("exit %d", code)
	}
	if why != "" {
		detail = why + "  " + detail
	}
	r.status.Done(ok, detail)

	s := r.newStep(v, round, results.PhaseAgent, start)
	s.OK, s.ExitCode, s.Detail = ok, code, why
	s.TokensInput, s.TokensOutput = delta.Input, delta.Output
	s.TokensCacheWrite, s.TokensCacheRead, s.TokensTotal = delta.CacheWrite, delta.CacheRead, delta.Total()
	s.ModelCalls = calls - callsBefore
	setUsage(&s, u)
	s.HarnessCostUSD, s.HarnessTurns = harnessResult(log)

	if ctx.Err() != nil {
		r.step(s)
		return context.Cause(ctx)
	}
	if err := sandbox.Chown(ctx, r.langImage, r.ws.dir); err != nil {
		return err
	}
	if err := r.ws.commit(ctx, fmt.Sprintf("agent: %s round %d", v, round)); err != nil {
		return err
	}
	s.WorkspaceFiles, s.WorkspaceLines, s.WorkspaceBytes = r.ws.stats(ctx)
	r.step(s)
	return nil
}

// newStep starts a steps.jsonl row with the run's identity filled in.
func (r *runner) newStep(v suite.Version, round int, phase string, start time.Time) results.Step {
	return results.Step{
		Schema: results.Schema, Run: r.rec.Run, Language: r.rec.Language, Harness: r.rec.Harness,
		Model: r.rec.Model, Version: v.String(), Round: round, Phase: phase,
		Started: start.UTC(), Seconds: time.Since(start).Seconds(),
	}
}

// step records a row, in memory and on disk at once, so a killed run keeps
// what it did.
func (r *runner) step(s results.Step) {
	r.steps = append(r.steps, s)
	b, _ := json.Marshal(s)
	fmt.Fprintf(r.stepsFile, "%s\n", b)
}

// harnessResult reads the cost and turn count a harness prints about itself
// as its last JSON line (Claude Code's --output-format json does).
func harnessResult(log string) (float64, int64) {
	lines := strings.Split(strings.TrimSpace(log), "\n")
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-20; i-- {
		var res struct {
			Cost  float64 `json:"total_cost_usd"`
			Turns int64   `json:"num_turns"`
		}
		if l := strings.TrimSpace(lines[i]); strings.HasPrefix(l, "{") && json.Unmarshal([]byte(l), &res) == nil {
			return res.Cost, res.Turns
		}
	}
	return 0, 0
}

// summarise folds one version's steps into its summary.
func summarise(version string, steps []results.Step) results.Version {
	vr := results.Version{Version: version}
	for _, s := range steps {
		switch s.Phase {
		case results.PhaseAgent:
			vr.TokensTotal += s.TokensTotal
			vr.ModelCalls += s.ModelCalls
			vr.HarnessCostUSD += s.HarnessCostUSD
			vr.AgentSeconds += s.Seconds
			vr.AgentCPUSeconds += s.CPUSeconds
			if s.WorkspaceLines > 0 {
				vr.WorkspaceLines = s.WorkspaceLines
			}
		case results.PhaseBuild:
			vr.BuildSeconds += s.Seconds
		case results.PhaseTest:
			if s.Round == 0 {
				vr.FirstTryPassed = s.TestsPassed
			}
			vr.FinalPassed, vr.TestsTotal, vr.FixRounds, vr.Passed = s.TestsPassed, s.TestsTotal, s.Round, s.OK
			if s.PeakMemBytes > vr.ServicePeakMem {
				vr.ServicePeakMem = s.PeakMemBytes
			}
		}
	}
	return vr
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

// finish writes run.json and prints the summary.
func (r *runner) finish(err error) {
	rec := &r.rec
	rec.Ended = time.Now().UTC()
	rec.Seconds = rec.Ended.Sub(rec.Started).Seconds()
	t, calls := r.meter.Total()
	rec.TokensInput, rec.TokensOutput, rec.TokensCacheWrite, rec.TokensCacheRead = t.Input, t.Output, t.CacheWrite, t.CacheRead
	rec.TokensTotal, rec.ModelCalls = t.Total(), calls
	rec.VersionsPassed, rec.HarnessCostUSD, rec.AgentSeconds, rec.AgentCPUSeconds = 0, 0, 0, 0
	for _, v := range rec.Versions {
		if v.Passed {
			rec.VersionsPassed++
		}
		rec.HarnessCostUSD += v.HarnessCostUSD
		rec.AgentSeconds += v.AgentSeconds
		rec.AgentCPUSeconds += v.AgentCPUSeconds
	}
	switch {
	case errors.Is(err, ErrBudget):
		rec.Stopped = "token budget spent"
	case err != nil && !errors.Is(err, ErrNotPass):
		rec.Stopped = err.Error()
	}
	if b, jerr := json.MarshalIndent(rec, "", "  "); jerr == nil {
		_ = os.WriteFile(filepath.Join(r.cfg.Out, "run.json"), b, 0o644)
	}
	r.status.Println("")
	writeSummary(r.status, *rec, r.cfg.Out)
}

func writeSummary(p *status.Printer, rec results.Run, out string) {
	for _, v := range rec.Versions {
		how := "fails"
		switch {
		case v.Passed && v.FixRounds == 0:
			how = "passes first try"
		case v.Passed:
			how = fmt.Sprintf("passes after %d fix round%s", v.FixRounds, plural(v.FixRounds))
		}
		p.Println(fmt.Sprintf("  %-7s %-28s %3d/%-3d  first try %3d/%-3d  %7s tok", v.Version, how,
			v.FinalPassed, v.TestsTotal, v.FirstTryPassed, v.TestsTotal, status.Count(v.TokensTotal)))
	}
	line := fmt.Sprintf("%d of %d versions pass in %s · %s tokens over %d calls · agent cpu %s",
		rec.VersionsPassed, len(rec.Versions), status.Duration(time.Duration(rec.Seconds*float64(time.Second))),
		status.Count(rec.TokensTotal), rec.ModelCalls,
		status.Duration(time.Duration(rec.AgentCPUSeconds*float64(time.Second))))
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

func setUsage(s *results.Step, u sandbox.Usage) {
	s.CPUSeconds, s.PeakMemBytes, s.MemGiBSeconds = u.CPU.Seconds(), u.PeakMem, u.MemTime
}
