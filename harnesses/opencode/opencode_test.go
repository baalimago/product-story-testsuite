package opencode

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// testdata/*.jsonl is opencode 1.19.6's run --format json output, from the
// argv Command builds, against scripted model servers (Anthropic Messages
// and OpenAI Responses), with the workspace path rewritten to /workspace.
func feed(t *testing.T, file string) ([]string, harness.Result) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(openCode{}, l)...)
	}
	return got, harness.Read(openCode{}, string(b))
}

func TestFeed(t *testing.T) {
	for file, want := range map[string][]string{
		// A fresh session: shell (exit 1), write, edit, read, grep, todos, reply.
		"anthropic.jsonl": {
			`"Step 0: calling bash"`, "bash  ls -la && false", "↳ tool error",
			`"Step 1: calling write"`, "write main.go  +3",
			`"Step 2: calling edit"`, "edit  main.go  +3 −1",
			`"Step 3: calling read"`, "read  main.go",
			`"Step 4: calling grep"`, "grep  println",
			`"Step 5: calling todowrite"`, "Todo  updated the plan",
			`"All done. …"`, "done",
		},
		// --continue on the same session; an edit whose oldString is missing.
		"anthropic-resume.jsonl": {`"Step 10: calling edit"`, "edit  main.go  +1 −1", "↳ tool error", `"All done. …"`, "done"},
		// GPT models edit with apply_patch.
		"openai.jsonl": {"apply_patch add store.go, update main.go", "bash  go vet ./... && exit 2", "↳ tool error", "done"},
		// The provider answers 401/429: OpenCode retries at once, forever,
		// with empty steps. Nothing to show.
		"provider-refused.jsonl": nil,
		"unknown-model.jsonl":    {"error: Unexpected server error. Check server logs for details.", "stopped with an error · done"},
	} {
		got, _ := feed(t, file)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", file, got, want)
		}
	}
}

func TestResult(t *testing.T) {
	// OpenCode prints a cost per step from its own price list, but no
	// total: psts prices the metered tokens instead.
	if _, r := feed(t, "anthropic.jsonl"); r.Reported || r.Failed || r.CostUSD != 0 {
		t.Fatalf("%+v", r)
	}
	if _, r := feed(t, "unknown-model.jsonl"); !r.Failed {
		t.Fatalf("%+v", r)
	}
}

func TestShellTool(t *testing.T) {
	evs := openCode{}.Parse(`{"type":"tool_use","part":{"type":"tool","tool":"bash","state":{"status":"completed","input":{"command":"go test ./..."},"metadata":{"exit":0}}}}`)
	if len(evs) != 1 || evs[0].Shell != "go test ./..." {
		t.Fatalf("%+v", evs)
	}
}

func auth(name string) harness.Auth {
	for _, a := range (openCode{}).Spec().Auth {
		if a.Name == name {
			return a
		}
	}
	panic(name)
}

func config(t *testing.T, argv []string) map[string]any {
	t.Helper()
	v, ok := strings.CutPrefix(argv[1], "OPENCODE_CONFIG_CONTENT=")
	if argv[0] != "env" || !ok {
		t.Fatalf("argv %q", argv)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(v), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestCommand(t *testing.T) {
	argv := openCode{}.Command(harness.Turn{Prompt: "-do it", Model: "claude-opus-5-5", Resume: true, Auth: auth("anthropic")})
	if got := strings.Join(argv[2:], " "); got != "opencode run --format json --model anthropic/claude-opus-5-5 --continue -- -do it" {
		t.Fatal(got)
	}
	cfg := config(t, argv)
	if cfg["snapshot"] != false || !reflect.DeepEqual(cfg["permission"], map[string]any{"*": "allow"}) {
		t.Fatalf("%v", cfg)
	}
	want := map[string]any{"anthropic": map[string]any{
		"options": map[string]any{"baseURL": "{env:ANTHROPIC_BASE_URL}"},
		"models":  map[string]any{"claude-opus-5-5": map[string]any{}},
	}}
	if !reflect.DeepEqual(cfg["provider"], want) {
		t.Fatalf("provider %v", cfg["provider"])
	}

	// No model: OpenCode's default for the provider, and no models entry.
	argv = openCode{}.Command(harness.Turn{Prompt: "go", Auth: auth("openai")})
	if got := strings.Join(argv[2:], " "); got != "opencode run --format json -- go" {
		t.Fatal(got)
	}
	want = map[string]any{"openai": map[string]any{"options": map[string]any{"baseURL": "{env:OPENAI_BASE_URL}"}}}
	if cfg := config(t, argv); !reflect.DeepEqual(cfg["provider"], want) {
		t.Fatalf("provider %v", cfg["provider"])
	}

	// A provider/model id is passed as it is.
	argv = openCode{}.Command(harness.Turn{Prompt: "go", Model: "openai/gpt-5.5", Auth: auth("openai")})
	if !strings.Contains(strings.Join(argv, " "), "--model openai/gpt-5.5 --") {
		t.Fatal(argv)
	}
}

func TestAuth(t *testing.T) {
	h := openCode{}
	if err := harness.Check(h); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("OPENAI_API_KEY", "sk-o")
	if a, key, err := harness.PickAuth(h, ""); err != nil || a.Name != "openai" || key != "sk-o" {
		t.Fatalf("%+v %q %v", a, key, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-a")
	if a, _, _ := harness.PickAuth(h, ""); a.Name != "anthropic" {
		t.Fatalf("both set picked %s, want anthropic (listed first)", a.Name)
	}
}
