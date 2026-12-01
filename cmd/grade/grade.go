// Package grade is the psts grade command: a full graded run of one agent
// harness implementing the Kennel API in one language.
package grade

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/bench"
	"github.com/baalimago/product-story-testsuite/internal/run"
	"github.com/baalimago/product-story-testsuite/internal/status"
	// The test packages register their tests in init.
	_ "github.com/baalimago/product-story-testsuite/internal/tests/animals"
	_ "github.com/baalimago/product-story-testsuite/internal/tests/v1"
)

type command struct {
	flagset *flag.FlagSet
	cfg     run.Config
	root    string
	out     string
}

// Command returns the grade command.
func Command() *command {
	c := &command{}
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.StringVar(&c.root, "root", ".", "suite checkout holding specs/, languages/, harnesses/ and prompts/")
	fs.StringVar(&c.cfg.Model, "model", "", "model passed to the harness; empty for the harness default")
	fs.StringVar(&c.cfg.Auth, "auth", "", "harness auth mode, e.g. api-key or subscription (default the first with a credential set)")
	fs.Int64Var(&c.cfg.MaxTokens, "max-tokens", 0, "stop-loss: stop the run once this many tokens are used; 0 = no limit")
	fs.IntVar(&c.cfg.Rounds, "rounds", 3, "fix rounds per version after failed tests")
	fs.StringVar(&c.cfg.From, "from", "", "first spec version (default the first)")
	fs.StringVar(&c.cfg.To, "to", "", "last spec version (default the newest one with tests)")
	fs.StringVar(&c.cfg.Prompt, "prompt", "", "prompt version under prompts/, e.g. v1 (default the newest)")
	fs.StringVar(&c.out, "out", "", "results directory (default results/<language>-<harness>-<time>)")
	fs.StringVar(&c.cfg.Agent.CPUs, "agent-cpus", "4", "CPU limit for the agent's container")
	fs.StringVar(&c.cfg.Agent.Memory, "agent-memory", "4g", "memory limit for the agent's container")
	fs.DurationVar(&c.cfg.AgentTimeout, "agent-timeout", time.Hour, "limit for one agent turn")
	fs.StringVar(&c.cfg.Service.CPUs, "cpus", "2", "CPU limit for the graded service")
	fs.StringVar(&c.cfg.Service.Memory, "memory", "1g", "memory limit for the graded service")
	fs.StringVar(&c.cfg.Build.CPUs, "build-cpus", "4", "CPU limit for ./build.sh")
	fs.StringVar(&c.cfg.Build.Memory, "build-memory", "4g", "memory limit for ./build.sh")
	fs.DurationVar(&c.cfg.BuildTimeout, "build-timeout", 10*time.Minute, "limit for ./build.sh")
	fs.DurationVar(&c.cfg.Wait, "wait", 30*time.Second, "how long ./start.sh has to answer GET /health")
	c.cfg.Bench = bench.Default()
	fs.IntVar(&c.cfg.Bench.Rate, "bench-rate", c.cfg.Bench.Rate, "benchmark arrival rate, requests per second; 0 turns benchmarks off")
	fs.DurationVar(&c.cfg.Bench.Duration, "bench-duration", c.cfg.Bench.Duration, "measured time per benchmark scenario")
	fs.DurationVar(&c.cfg.Bench.Warmup, "bench-warmup", c.cfg.Bench.Warmup, "warm-up before each benchmark scenario is measured")
	fs.IntVar(&c.cfg.Bench.Animals, "bench-animals", c.cfg.Bench.Animals, "animals seeded before the benchmarks")
	fs.IntVar(&c.cfg.MaxProblems, "max-problems", 25, "cap on distinct problems in a report; 0 = all")
	c.flagset = fs
	return c
}

func (c *command) Flagset() *flag.FlagSet { return c.flagset }

func (c *command) Describe() string {
	return "run an agent harness through every spec version and grade it"
}

func (c *command) Help() string {
	return `grade <language> <harness> [flags]
Runs the whole product story. For each spec version the agent, in its own
container, gets SPEC/ and TASK.md in a git workspace and implements the
change. The workspace is then built (./build.sh) and started (./start.sh) in
fresh containers from the language image, and the hidden tests run. When
tests fail the agent gets REPORT.md and up to -rounds fix rounds. After a
version's last round the service is load benchmarked (from 1.1.0): seeded
through its API, then driven at a fixed rate per scenario. Benchmarks are
recorded for comparison and never fail a version.

The agent's model traffic goes through a meter on the Docker bridge that
holds the real credential (an API key, or a subscription token from
claude setup-token, read from the host environment) and counts tokens;
-max-tokens stops the run when the budget is spent. -auth picks which
credential; by default the first one set. A live status line shows the version, phase, tokens, CPU,
memory and elapsed time.

Results go to -out: run.json, steps.jsonl, model-calls.jsonl, reports/,
logs/ and the workspace with one commit per step. Exits 1 unless every
version passes.
	-model          model passed to the harness (default the harness's own)
	-auth           api-key or subscription (default the first whose variable is set)
	-max-tokens     stop-loss on total tokens; 0 = no limit
	-rounds         fix rounds per version (default 3)
	-from, -to      spec version range (default first to newest with tests)
	-prompt         prompt version, e.g. v1 (default newest)
	-out            results directory (default results/<language>-<harness>-<time>)
	-agent-cpus, -agent-memory, -agent-timeout   agent limits (default 4, 4g, 1h)
	-build-cpus, -build-memory, -build-timeout   ./build.sh limits (default 4, 4g, 10m)
	-cpus, -memory  graded service limits (default 2, 1g)
	-bench-rate     benchmark requests per second; 0 = no benchmarks (default 200)
	-bench-warmup, -bench-duration   per scenario (default 10s, 30s)
	-bench-animals  animals seeded before the benchmarks (default 2000)
	-wait           time for GET /health to answer (default 30s)
	-max-problems   cap on problems in a report (default 25)
	-root           suite checkout (default .)`
}

func (c *command) Setup(context.Context) error {
	// The flag package stops at the first positional, so parse what follows
	// the positionals too: psts grade go claude-code -max-tokens 1000000.
	var pos []string
	for rest := c.flagset.Args(); len(rest) > 0; rest = c.flagset.Args() {
		pos = append(pos, rest[0])
		if err := c.flagset.Parse(rest[1:]); err != nil {
			return err
		}
	}
	if len(pos) != 2 {
		return errors.New("usage: psts grade <language> <harness> [flags], e.g. psts grade go claude-code")
	}
	c.cfg.Language, c.cfg.Harness = pos[0], pos[1]
	if c.cfg.Rounds < 0 || c.cfg.MaxTokens < 0 {
		return errors.New("-rounds and -max-tokens can't be negative")
	}
	c.cfg.Root = run.RootAt(c.root)
	c.cfg.Out = c.out
	if c.cfg.Out == "" {
		c.cfg.Out = filepath.Join("results", fmt.Sprintf("%s-%s-%s", pos[0], pos[1], time.Now().Format("20060102-150405")))
	}
	if _, err := os.Stat(filepath.Join(c.cfg.Out, "workspace")); err == nil {
		return fmt.Errorf("%s already holds a run; pick another -out", c.cfg.Out)
	}
	if abs, err := filepath.Abs(c.cfg.Out); err == nil {
		c.cfg.Out = abs // the workspace is bind-mounted, which needs an absolute path
	}
	return nil
}

func (c *command) Run(ctx context.Context) error {
	p := status.New(os.Stdout)
	defer p.Close()
	// A failing version or the stop-loss is already in the summary; the
	// error only sets the exit status.
	return run.Run(ctx, c.cfg, p)
}
