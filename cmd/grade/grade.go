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
	runs    int
}

// Command returns the grade command.
func Command() *command {
	c := &command{}
	fs := flag.NewFlagSet("grade", flag.ContinueOnError)
	fs.StringVar(&c.root, "root", ".", "suite checkout holding specs/, languages/ and prompts/")
	fs.StringVar(&c.cfg.Model, "model", "", "model passed to the harness; empty for the harness default")
	fs.StringVar(&c.cfg.Auth, "auth", "", "harness auth mode, e.g. api-key or subscription (default the first with a credential set)")
	fs.Int64Var(&c.cfg.MaxTokens, "max-tokens", 0, "stop-loss: stop the run once this many tokens are used; 0 = no limit")
	fs.StringVar(&c.cfg.Replay, "replay", "", "grade the code of an earlier run again, version by version, with no agent: a results directory")
	fs.IntVar(&c.runs, "runs", 1, "repeat the whole run this many times, for averages per language")
	fs.StringVar(&c.cfg.State, "state", run.StateFresh, "what a new agent session finds in the harness's own state folder: fresh (nothing) or kept (what the session before left)")
	fs.StringVar(&c.cfg.Session, "session", run.SessionVersion, "how long an agent session lasts: version (new at each spec version), major, run, or turn")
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
	fs.BoolVar(&c.cfg.DB, "db", true, "give the service a Postgres database that keeps its data from version to version (-db=false to turn off)")
	fs.StringVar(&c.cfg.Database.CPUs, "db-cpus", "2", "CPU limit for the database (with -db)")
	fs.StringVar(&c.cfg.Database.Memory, "db-memory", "1g", "memory limit for the database (with -db)")
	fs.StringVar(&c.cfg.Build.CPUs, "build-cpus", "4", "CPU limit for ./build.sh")
	fs.StringVar(&c.cfg.Build.Memory, "build-memory", "4g", "memory limit for ./build.sh")
	fs.DurationVar(&c.cfg.BuildTimeout, "build-timeout", 10*time.Minute, "limit for ./build.sh")
	fs.DurationVar(&c.cfg.Wait, "wait", 30*time.Second, "how long ./start.sh has to answer GET /health")
	c.cfg.Bench = bench.Default()
	fs.IntVar(&c.cfg.Bench.Rate, "bench-rate", c.cfg.Bench.Rate, "benchmark arrival rate, requests per second; 0 turns benchmarks off")
	fs.DurationVar(&c.cfg.Bench.Duration, "bench-duration", c.cfg.Bench.Duration, "measured time per benchmark scenario")
	fs.DurationVar(&c.cfg.Bench.Warmup, "bench-warmup", c.cfg.Bench.Warmup, "warm-up before each benchmark scenario is measured")
	fs.IntVar(&c.cfg.Bench.Animals, "bench-animals", c.cfg.Bench.Animals, "animals seeded before the benchmarks")
	fs.DurationVar(&c.cfg.Bench.Timeout, "bench-timeout", c.cfg.Bench.Timeout, "a benchmark request without a response by then has timed out")
	fs.DurationVar(&c.cfg.Bench.SeedTimeout, "bench-seed-timeout", c.cfg.Bench.SeedTimeout, "how long one request may take while the benchmark data is loaded")
	fs.BoolVar(&c.cfg.BenchFull, "bench-full", false, "run every benchmark scenario at every version, not only at checkpoints")
	fs.Float64Var(&c.cfg.Bench.MaxTimeoutPct, "bench-max-timeouts", c.cfg.Bench.MaxTimeoutPct, "speed gate: percent of a scenario's requests that may time out before the version fails")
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
tests fail the agent gets REPORT.md and up to -rounds fix rounds. Once the
tests pass the service is load benchmarked (from 1.1.0): seeded through its
API, then driven at a fixed rate per scenario. The benchmark is a speed
gate: if more than -bench-max-timeouts percent of a scenario's requests
time out, or seeding does, the version fails and the agent gets a fix
round with the numbers in REPORT.md.

The agent's model traffic goes through a meter on the Docker bridge that
holds the real credential (an API key, or a subscription token from
claude setup-token, read from the host environment) and counts tokens;
-max-tokens stops the run when the budget is spent. -auth picks which
credential; by default the first one set. A live status line shows the version, phase, tokens, CPU,
memory and elapsed time.

Results go to -out: run.json, steps.jsonl, model-calls.jsonl, reports/,
logs/ and the workspace with one commit per step. Exits 1 unless every
version passes.

-runs N repeats the whole run N times, one after the other, each from an
empty workspace and a fresh agent session, into <out>-1 ... <out>-N. One
run says little about a language; psts report groups runs by language,
harness and model and shows the average and spread.
	-replay         a results directory: grade that run's code again, each
	                version -rounds+1 times, with no agent and no tokens.
	                Checks the suite and the grader: the same code must
	                get the same result every time (exit 1 if not).
	                Results go to replays/ unless -out says otherwise
	-runs           repeat the run N times (default 1)
	-session        version: a new agent session at each spec version, so
	                every release starts from the code alone (default);
	                major: one per major release (1.0.0, 2.0.0, 3.0.0);
	                run: one for the whole story; turn: a new one every
	                turn. Fix rounds continue their version's session,
	                except with turn
	-state          fresh: a new session starts with an empty harness state
	                folder (no memory files, no earlier transcripts), like
	                a new developer who is handed the workspace and nothing
	                else (default); kept: the folder of the session before
	                stays, like the same developer coming back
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
	-db             the service keeps its data in a provided Postgres from
	                version to version: each round starts from the last
	                version's data, the service is killed once mid-test and
	                must keep what it acknowledged, and runs read-only. The
	                agent gets a scratch copy; ./build.sh gets none.
	                On by default; -db=false runs without one
	-db-cpus, -db-memory   database limits (default 2, 1g)
	-bench-rate     benchmark requests per second; 0 = no benchmarks (default 50)
	-bench-warmup, -bench-duration   per scenario (default 3s, 10s)
	-bench-full     every scenario at every version (default: the mixed one,
	                and all of them where one starts, at the end of each
	                major and at the end of the run)
	-bench-animals  animals seeded before the benchmarks (default 2000)
	-bench-timeout  per request; slower counts as timed out (default 100ms)
	-bench-seed-timeout   per request while the data is loaded, which is
	                not part of the load test (default 10s)
	-bench-max-timeouts   percent of requests that may time out (default 1)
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
	switch c.cfg.Session {
	case run.SessionMajor, run.SessionRun, run.SessionVersion, run.SessionTurn:
	default:
		return fmt.Errorf("-session must be major, version, run or turn, not %q", c.cfg.Session)
	}
	if c.cfg.State != run.StateFresh && c.cfg.State != run.StateKept {
		return fmt.Errorf("-state must be fresh or kept, not %q", c.cfg.State)
	}
	if c.runs < 1 {
		return errors.New("-runs must be at least 1")
	}
	c.cfg.Root = run.RootAt(c.root)
	c.cfg.Out = c.out
	if c.cfg.Replay != "" {
		abs, err := filepath.Abs(c.cfg.Replay)
		if err != nil {
			return err
		}
		found := false
		for _, name := range []string{run.HistoryDir, filepath.Join("workspace", ".git"), "versions"} {
			if _, err := os.Stat(filepath.Join(abs, name)); err == nil {
				found = true
			}
		}
		if !found {
			return fmt.Errorf("-replay: %s holds no run (no %s, no workspace/.git and no versions/)", c.cfg.Replay, run.HistoryDir)
		}
		c.cfg.Replay = abs
		if c.cfg.Out == "" {
			c.cfg.Out = filepath.Join("replays", fmt.Sprintf("%s-%s", filepath.Base(abs), time.Now().Format("20060102-150405")))
		}
	}
	if c.cfg.Out == "" {
		c.cfg.Out = filepath.Join("results", fmt.Sprintf("%s-%s-%s", pos[0], pos[1], time.Now().Format("20060102-150405")))
	}
	if abs, err := filepath.Abs(c.cfg.Out); err == nil {
		c.cfg.Out = abs // the workspace is bind-mounted, which needs an absolute path
	}
	for _, out := range c.outs() {
		if _, err := os.Stat(filepath.Join(out, "workspace")); err == nil {
			return fmt.Errorf("%s already holds a run; pick another -out", out)
		}
	}
	return nil
}

// outs is the results directory of each repeat.
func (c *command) outs() []string {
	if c.runs == 1 {
		return []string{c.cfg.Out}
	}
	var out []string
	for i := 1; i <= c.runs; i++ {
		out = append(out, fmt.Sprintf("%s-%d", c.cfg.Out, i))
	}
	return out
}

func (c *command) Run(ctx context.Context) error {
	var failed error
	outs := c.outs()
	for i, out := range outs {
		if ctx.Err() != nil {
			break
		}
		cfg := c.cfg
		cfg.Out = out
		if len(outs) > 1 {
			cfg.Series, cfg.Repeat, cfg.Of = filepath.Base(c.cfg.Out), i+1, len(outs)
		}
		p := status.New(os.Stdout)
		// A failing version or the stop-loss is already in the summary; the
		// error only sets the exit status. The budget is per run, so the
		// next repeat still runs.
		err := run.Run(ctx, cfg, p)
		p.Close()
		if err != nil && failed == nil {
			failed = err
		}
		if err != nil && !errors.Is(err, run.ErrNotPass) && !errors.Is(err, run.ErrBudget) && !errors.Is(err, run.ErrUnstable) {
			return err // setup broke; the next repeat would break the same way
		}
	}
	if len(outs) > 1 {
		fmt.Printf("\n%d runs. Compare them: psts report %s-*\n", len(outs), c.cfg.Out)
	}
	return failed
}
