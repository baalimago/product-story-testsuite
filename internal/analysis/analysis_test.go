package analysis

import (
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// workspace builds a results directory with a git workspace holding one
// commit and tag per version, from the given files.
func workspace(t *testing.T, versions map[string]map[string]string, order []string) string {
	t.Helper()
	dir := t.TempDir()
	ws := filepath.Join(dir, "workspace")
	gitIn := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn("init", "-q", "-b", "main")
	for _, v := range order {
		for name, body := range versions[v] {
			p := filepath.Join(ws, name)
			if body == "" {
				os.Remove(p)
				continue
			}
			os.MkdirAll(filepath.Dir(p), 0o755)
			if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		gitIn("add", "-A")
		gitIn("commit", "-q", "--allow-empty", "-m", v)
		gitIn("tag", v)
	}
	return dir
}

const mainGo = `package main

// main starts the service.
func main() {
	/* a block
	   comment */
	println("hi")

	serve()
}
`

const serveGo = `package main

func serve() {
	for i := 0; i < 3; i++ {
		println(i)
	}
}
`

const testGo = `package main

import "testing"

func TestServe(t *testing.T) { serve() }

func TestOther(t *testing.T) {}
`

func TestLoadMeasuresCodeTestsDepsAndChurn(t *testing.T) {
	dir := workspace(t, map[string]map[string]string{
		"1.0.0": {"main.go": mainGo, "go.mod": "module k\n\ngo 1.27\n", "SPEC/openapi.yaml": "x: 1\n", "TASK.md": "do it\n"},
		"1.1.0": {"serve.go": serveGo, "serve_test.go": testGo, "go.mod": "module k\n\ngo 1.27\n\nrequire (\n\tgithub.com/a/b v1.0.0\n\tgithub.com/c/d v1.0.0 // indirect\n)\n"},
	}, []string{"1.0.0", "1.1.0"})
	os.MkdirAll(filepath.Join(dir, "logs"), 0o755)
	log := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"cd /workspace && go build ./... && (./start.sh &) ; curl -s localhost:8080/health"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","is_error":true}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}},{"type":"tool_use","name":"Edit","input":{}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"cat > x.go <<'EOF'\ncurl is mentioned in a heredoc\nEOF"}}]}}
not json
`
	os.WriteFile(filepath.Join(dir, "logs", "1.1.0-r0-agent.log"), []byte(log), 0o644)
	os.WriteFile(filepath.Join(dir, "logs", "1.1.0-r1-agent.log"), []byte(log), 0o644)

	r, err := Load(context.Background(), dir, []string{"1.0.0", "1.1.0", "1.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Versions) != 2 {
		t.Fatalf("want the two tagged versions, got %d", len(r.Versions))
	}
	v0, v1 := r.Versions[0].Code, r.Versions[1].Code
	// main.go: 5 code lines, 3 comment lines, 2 blank.
	if v0.CodeLines != 5 || v0.CommentLines != 3 || v0.BlankLines != 2 || v0.SourceFiles != 1 || v0.Files != 2 {
		t.Errorf("1.0.0 code: %+v", v0)
	}
	if v0.Added != 13 || v0.Removed != 0 {
		t.Errorf("1.0.0 churn counts only the agent's files: %+v", v0)
	}
	if v1.TestFiles != 1 || v1.TestCases != 2 || v1.TestLines != 4 || v1.Dependencies != 1 {
		t.Errorf("1.1.0 tests and deps: %+v", v1)
	}
	if v1.Added != 19 || v1.Removed != 0 {
		t.Errorf("1.1.0 churn: %+v", v1)
	}
	a := r.Versions[1].Agent
	if a.ToolCalls != 8 || a.ToolErrors != 2 || a.Shell != 6 || a.Builds != 2 || a.TestRuns != 2 || a.HTTPProbes != 2 || a.Starts != 2 || a.Tools["Edit"] != 2 {
		t.Errorf("agent over two rounds: %+v", a)
	}
	if r.Versions[0].Agent.ToolCalls != 0 {
		t.Error("1.0.0 has no logs")
	}
}

func TestSimilarity(t *testing.T) {
	a := Version{print: fingerprintOf([]file{{"main.go", []byte(mainGo + serveGo)}})}
	renamedComments := Version{print: fingerprintOf([]file{{"main.go", []byte("// other words\n" + mainGo + serveGo)}})}
	other := Version{print: fingerprintOf([]file{{"x.go", []byte(testGo)}})}
	if s := Similarity(a, a); s != 1 {
		t.Errorf("same code: %v", s)
	}
	if s := Similarity(a, renamedComments); s != 1 {
		t.Errorf("comments don't count: %v", s)
	}
	if s := Similarity(a, other); s > 0.2 {
		t.Errorf("different code: %v", s)
	}
}

func TestNoWorkspace(t *testing.T) {
	r, err := Load(context.Background(), t.TempDir(), []string{"1.0.0"})
	if err != nil || len(r.Versions) != 0 {
		t.Fatalf("got %+v %v", r, err)
	}
}

func TestRustInlineTestsAndDeps(t *testing.T) {
	src := "fn main() {}\n\n#[cfg(test)]\nmod tests {\n    #[test]\n    fn works() {}\n}\n"
	c := measure([]file{{"src/main.rs", []byte(src)}, {"Cargo.toml", []byte("[package]\nname = \"k\"\n\n[dependencies]\naxum = \"0.7\"\ntokio = { version = \"1\" }\n\n[dev-dependencies]\nreqwest = \"0.12\"\n")}})
	if c.TestFiles != 1 || c.TestCases != 1 || c.TestLines != 5 || c.CodeLines != 6 || c.Dependencies != 3 {
		t.Fatalf("%+v", c)
	}
}

func TestChangesSurvivalRewritesRegressions(t *testing.T) {
	dir := workspace(t, map[string]map[string]string{
		"1.0.0": {"main.go": mainGo, "SPEC/openapi.yaml": "a: 1\n"},
		"1.1.0": {"serve.go": serveGo, "SPEC/openapi.yaml": "a: 2\nb: 1\n"},
		"1.2.0": {"main.go": "", "serve.go": "", "app.go": testGo},
	}, []string{"1.0.0", "1.1.0", "1.2.0"})
	reports := filepath.Join(dir, "reports")
	os.MkdirAll(reports, 0o755)
	write := func(name, body string) { os.WriteFile(filepath.Join(reports, name), []byte(body), 0o644) }
	write("1.0.0-r0.json", `{"results":[{"id":"a","passed":false},{"id":"b","passed":true}]}`)
	write("1.0.0-r1.json", `{"results":[{"id":"a","passed":true},{"id":"b","passed":true}]}`)
	write("1.1.0-r0.json", `{"results":[{"id":"a","passed":false},{"id":"b","passed":true},{"id":"c","passed":false}]}`)

	r, err := Load(context.Background(), dir, []string{"1.0.0", "1.1.0", "1.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	v0, v1, v2 := r.Versions[0].Change, r.Versions[1].Change, r.Versions[2].Change
	if v0.FilesTouched != 1 || v0.SpecLines != 1 || v1.FilesTouched != 1 || v1.SpecLines != 3 {
		t.Errorf("touched and spec: %+v %+v", v0, v1)
	}
	// 1.2.0 deleted everything earlier versions wrote.
	if v0.Survival != 0 || v1.Survival != 0 || v2.Survival != 1 {
		t.Errorf("survival: %v %v %v", v0.Survival, v1.Survival, v2.Survival)
	}
	if v1.Rewrite || !v2.Rewrite {
		t.Errorf("1.2.0 replaced the code: %v %v", v1.Kept, v2.Kept)
	}
	if v1.Regressions != 1 {
		t.Errorf("a passed at the end of 1.0.0 and fails at 1.1.0: %d", v1.Regressions)
	}
}

// The archive keeps a cut-down fingerprint: two of them give about the
// similarity the whole fingerprints give, and a saved run reads back.
func TestSketchAndArchive(t *testing.T) {
	a, b := fingerprint{}, fingerprint{}
	for i := uint64(0); i < 40000; i++ {
		h := i * 0x9E3779B97F4A7C15 // spread over the range, like a hash
		if i < 30000 {
			a[h] = struct{}{}
		}
		if i >= 10000 {
			b[h] = struct{}{}
		}
	}
	exact := a.jaccard(b) // 20000 of 40000
	if got := sketchOf(a).jaccard(sketchOf(b)); math.Abs(got-exact) > 0.07 {
		t.Errorf("sketches say %.3f, the fingerprints %.3f", got, exact)
	}
	small := fingerprint{1: {}, 2: {}, 3: {}}
	if got := sketchOf(small).jaccard(sketchOf(fingerprint{2: {}, 3: {}, 4: {}})); got != 0.5 {
		t.Errorf("whole sketches must be exact: %v, want 0.5", got)
	}

	dir := t.TempDir()
	run := Run{Versions: []Version{
		{Version: "1.0.0", Code: Code{CodeLines: 10}, Change: Change{Kept: math.NaN(), Survival: 0.5}, sketch: sketchOf(a)},
		{Version: "1.1.0", Code: Code{CodeLines: 12}, Agent: Agent{ToolCalls: 3}, Change: Change{Kept: 0.9, Survival: math.NaN()}, sketch: sketchOf(b)},
	}}
	if err := Save(dir, run); err != nil {
		t.Fatal(err)
	}
	back, err := Load(context.Background(), dir, []string{"1.0.0", "1.1.0"})
	if err != nil || len(back.Versions) != 2 {
		t.Fatalf("read back %d versions: %v", len(back.Versions), err)
	}
	v0, v1 := back.Versions[0], back.Versions[1]
	if v0.CodeLines != 10 || !math.IsNaN(v0.Kept) || v0.Survival != 0.5 || v1.ToolCalls != 3 || v1.Kept != 0.9 || !math.IsNaN(v1.Survival) {
		t.Errorf("read back %+v and %+v", v0, v1)
	}
	if got, want := Similarity(v0, v1), Similarity(run.Versions[0], run.Versions[1]); got != want {
		t.Errorf("similarity after reading back %v, before %v", got, want)
	}
}
