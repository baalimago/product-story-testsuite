package claudecode

import (
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

func TestFeed(t *testing.T) {
	h := claudeCode{}
	for line, want := range map[string][]string{
		`{"type":"system","subtype":"init","model":"claude-sonnet"}`: {"session started · claude-sonnet"},
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Adding a check\nmore"},{"type":"tool_use","name":"Edit","input":{"file_path":"/workspace/main.go","old_string":"a\nb","new_string":"a\nb\nc"}}]}}`: {`"Adding a check …"`, "Edit  main.go  +3 −2"},
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`:                                                                                                 {"Bash  go test ./..."},
		`{"type":"user","message":{"content":[{"type":"tool_result","is_error":true}]}}`:                                                                                                                                     {"↳ tool error"},
		`{"type":"result","num_turns":23,"total_cost_usd":1.844}`:                                                                                                                                                            {"done · 23 turns · $1.84"},
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hm"}]}}`:                                                                                                                                   nil,
		`plain text`: {"plain text"},
	} {
		if got := harness.FeedLines(h, line); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", line, got, want)
		}
	}
}

func TestResult(t *testing.T) {
	log := strings.Join([]string{
		`{"type":"system","subtype":"init","model":"claude-opus-5-5"}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go build ./..."}}]}}`,
		`{"type":"result","num_turns":4,"total_cost_usd":0.5,"modelUsage":{"claude-opus-5-5":{"costUSD":0.4},"claude-haiku-5-5":{"costUSD":0.1}}}`,
	}, "\n")
	r := harness.Read(claudeCode{}, log)
	if !r.Reported || r.CostUSD != 0.5 || r.Turns != 4 || r.Models["claude-opus-5-5"] != 0.4 || len(r.Models) != 2 {
		t.Fatalf("%+v", r)
	}
}

// A continued session reports its total so far: the turn costs what this
// command added.
func TestResultOfAContinuedSession(t *testing.T) {
	log := `{"type":"result","num_turns":3,"total_cost_usd":4,"modelUsage":{"a":{"costUSD":3},"b":{"costUSD":1}},"model_usage_since_last_result":{"a":{"costUSD":0.25},"b":{"costUSD":0.5}}}`
	r := harness.Read(claudeCode{}, log)
	if !r.Reported || r.CostUSD != 0.75 || r.Models["a"] != 0.25 || r.Models["b"] != 0.5 {
		t.Fatalf("%+v", r)
	}
}

func TestAuthModes(t *testing.T) {
	h := claudeCode{}
	if err := harness.Check(h); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "sub-token")
	a, key, err := harness.PickAuth(h, "")
	if err != nil || a.Name != "subscription" || key != "sub-token" || a.Header != "Authorization" {
		t.Fatalf("default with only a subscription token: %+v %q %v", a, key, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "api-key")
	if a, _, _ := harness.PickAuth(h, ""); a.Name != "api-key" {
		t.Fatalf("default with both set picked %s, want api-key (listed first)", a.Name)
	}
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	if _, _, err := harness.PickAuth(h, "subscription"); err == nil || !strings.Contains(err.Error(), "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Fatalf("missing token: %v", err)
	}
	if _, _, err := harness.PickAuth(h, "nope"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

func TestCommand(t *testing.T) {
	got := strings.Join(claudeCode{}.Command(harness.Turn{Prompt: "do it", Model: "m1", Resume: true}), " ")
	if got != "claude -p do it --output-format stream-json --verbose --dangerously-skip-permissions --model m1 --continue" {
		t.Fatal(got)
	}
}
