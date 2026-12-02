package analysis

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Models reads which models answered in a run, from every agent log in
// logsDir: Claude Code's result events carry modelUsage with the cost per
// model, its init event the model it started with. Most spent
// first; nil when no log says.
func Models(logsDir string) []results.ModelUse {
	paths, _ := filepath.Glob(filepath.Join(logsDir, "*-agent.log"))
	by := map[string]*results.ModelUse{}
	use := func(m string) *results.ModelUse {
		if by[m] == nil {
			by[m] = &results.ModelUse{Model: m}
		}
		return by[m]
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			line := sc.Bytes()
			if len(line) == 0 || line[0] != '{' {
				continue
			}
			var ev struct {
				Type       string `json:"type"`
				Subtype    string `json:"subtype"`
				Model      string `json:"model"`
				ModelUsage map[string]struct {
					CostUSD float64 `json:"costUSD"`
				} `json:"modelUsage"`
			}
			if json.Unmarshal(line, &ev) != nil {
				continue
			}
			switch {
			case ev.Type == "system" && ev.Subtype == "init" && ev.Model != "":
				use(ev.Model)
			case ev.Type == "result":
				for m, u := range ev.ModelUsage {
					use(m).CostUSD += u.CostUSD
				}
			}
		}
		f.Close()
	}
	var out []results.ModelUse
	for _, m := range by {
		m.CostUSD = float64(int64(m.CostUSD*1e6+0.5)) / 1e6
		out = append(out, *m)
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
// from logs/<version>-r<round>-agent.log. Only Claude Code's stream-json
// output is understood so far; other harnesses give zeros.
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
func agentLogs(dir, v string) Agent {
	var a Agent
	paths, _ := filepath.Glob(filepath.Join(dir, v+"-r*-agent.log"))
	sort.Strings(paths)
	for _, p := range paths {
		a.add(p)
	}
	return a
}

func (a *Agent) add(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var ev struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type    string `json:"type"`
					Name    string `json:"name"`
					IsError bool   `json:"is_error"`
					Input   struct {
						Command string `json:"command"`
					} `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		for _, c := range ev.Message.Content {
			switch {
			case ev.Type == "assistant" && c.Type == "tool_use":
				a.ToolCalls++
				if a.Tools == nil {
					a.Tools = map[string]int{}
				}
				a.Tools[c.Name]++
				if c.Name == "Bash" {
					a.shell(c.Input.Command)
				}
			case ev.Type == "user" && c.Type == "tool_result" && c.IsError:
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
