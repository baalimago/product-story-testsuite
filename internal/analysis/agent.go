package analysis

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Models reads which models answered in a run, from every agent log in
// logsDir, read through the run's harness: the models its sessions started
// with and the cost per model it reported. Most spent first; nil when no
// log says. Runs record this in run.json since psts priced every harness;
// this is for older runs.
func Models(logsDir string) []results.ModelUse {
	h := runHarness(filepath.Dir(logsDir))
	paths, _ := filepath.Glob(filepath.Join(logsDir, "*-agent.log"))
	by := map[string]float64{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for m, c := range harness.Read(h, string(b)).Models {
			by[m] += c
		}
	}
	var out []results.ModelUse
	for m, c := range by {
		out = append(out, results.ModelUse{Model: m, CostUSD: float64(int64(c*1e6+0.5)) / 1e6})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CostUSD != out[j].CostUSD {
			return out[i].CostUSD > out[j].CostUSD
		}
		return out[i].Model < out[j].Model
	})
	return out
}

// Agent is how the agent worked on one version, over all its rounds, read
// from logs/<version>-r<round>-agent.log through the harness's own Parse.
type Agent struct {
	ToolCalls  int `json:"tool_calls"`
	ToolErrors int `json:"tool_errors"`
	// Tool calls by tool name (Read, Edit, Bash, ...).
	Tools map[string]int `json:"-"`
	// Shell commands by what they do. One command can do several things
	// (build && start && curl), so these can add up to more than Shell.
	Shell      int `json:"shell_commands"`
	Builds     int `json:"builds"`      // compiling, type checking, installing dependencies, ./build.sh
	TestRuns   int `json:"test_runs"`   // running a test suite: go test, cargo test, mvn test, npm test...
	HTTPProbes int `json:"http_probes"` // commands that call the service by hand: curl, wget
	Starts     int `json:"starts"`      // starting the service: ./start.sh, go run, java -jar...
	Scripts    int `json:"scripts"`     // editing or generating code with python, sed -i, perl
}

var (
	buildCmd = regexp.MustCompile(`(^|[\s;&|(])(go (build|vet)|cargo (build|check|clippy)|mvn\b[^;&|]*\b(package|compile|install)\b|gradle\w*\b[^;&|]*\b(build|assemble)\b|tsc\b|npx tsc\b|npm (ci|install|i)\b|npm run build|pnpm (install|build)|yarn( install| build)?\b|javac\b|\./build\.sh)`)
	testCmd  = regexp.MustCompile(`(^|[\s;&|(])(go test|cargo test|cargo nextest|mvn\b[^;&|]*\b(test|verify)\b|gradle\w*\b[^;&|]*\btest\b|npm (run )?test|npx (jest|vitest|mocha)|node --test|vitest|jest\b|pytest|bun test|deno test)`)
	httpCmd  = regexp.MustCompile(`(^|[\s;&|(])(curl|wget|http|xh|hey|ab|wrk)\s`)
	startCmd = regexp.MustCompile(`(^|[\s;&|(])(\./start\.sh|go run|cargo run|java -jar|node \S+\.(js|mjs|cjs)|npx (tsx|ts-node)|npm (run )?start|mvn\b[^;&|]*exec:java)`)
	scriptCm = regexp.MustCompile(`(^|[\s;&|(])(python3?|perl)\b|sed -i`)
)

// agentLogs reads every round's log for version v in dir.
func agentLogs(dir, v string, h harness.Harness) Agent {
	var a Agent
	paths, _ := filepath.Glob(filepath.Join(dir, v+"-r*-agent.log"))
	sort.Strings(paths)
	for _, p := range paths {
		a.add(p, h)
	}
	return a
}

func (a *Agent) add(path string, h harness.Harness) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		for _, e := range h.Parse(sc.Text()) {
			switch e.Kind {
			case harness.Tool:
				a.ToolCalls++
				if a.Tools == nil {
					a.Tools = map[string]int{}
				}
				a.Tools[e.Tool]++
				if e.Shell != "" {
					a.shell(e.Shell)
				}
			case harness.ToolError:
				a.ToolErrors++
			}
		}
	}
}

func (a *Agent) shell(cmd string) {
	a.Shell++
	// Heredoc bodies are data (often a whole source file), not commands.
	if i := strings.Index(cmd, "<<"); i >= 0 {
		if nl := strings.IndexByte(cmd[i:], '\n'); nl >= 0 {
			cmd = cmd[:i+nl]
		}
	}
	for _, c := range []struct {
		re *regexp.Regexp
		n  *int
	}{{buildCmd, &a.Builds}, {testCmd, &a.TestRuns}, {httpCmd, &a.HTTPProbes}, {startCmd, &a.Starts}, {scriptCm, &a.Scripts}} {
		if c.re.MatchString(cmd) {
			*c.n++
		}
	}
}

// runHarness is the harness of the run in dir, from its run.json; runs
// without one, or from a harness this psts doesn't have, are read as
// Claude Code's, the only harness before there were others.
func runHarness(dir string) harness.Harness {
	var rec struct {
		Harness string `json:"harness"`
	}
	if b, err := os.ReadFile(filepath.Join(dir, "run.json")); err == nil {
		_ = json.Unmarshal(b, &rec)
	}
	if h, err := harness.Get(rec.Harness); err == nil {
		return h
	}
	h, _ := harness.Get("claude-code")
	return h
}
