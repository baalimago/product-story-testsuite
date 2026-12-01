package harness

import (
	"strings"
	"testing"
)

func TestClaudeCodeAuthModes(t *testing.T) {
	h, err := Load("../../harnesses", "claude-code")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "sub-token")
	a, key, err := h.PickAuth("")
	if err != nil || a.Name != "subscription" || key != "sub-token" || a.Header != "Authorization" {
		t.Fatalf("default with only a subscription token: %+v %q %v", a, key, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "api-key")
	if a, _, _ := h.PickAuth(""); a.Name != "api-key" {
		t.Fatalf("default with both set picked %s, want api-key (listed first)", a.Name)
	}
	if a, key, _ := h.PickAuth("subscription"); a.Name != "subscription" || key != "sub-token" {
		t.Fatalf("-auth subscription picked %s", a.Name)
	}
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	if _, _, err := h.PickAuth("subscription"); err == nil || !strings.Contains(err.Error(), "CLAUDE_CODE_OAUTH_TOKEN") {
		t.Fatalf("missing token: %v", err)
	}
	if _, _, err := h.PickAuth("nope"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

func TestArgv(t *testing.T) {
	h := Harness{Config: Config{
		Command: []string{"x", "-p", "{prompt}"}, ModelArgs: []string{"--model", "{model}"},
		ResumeArgs: []string{"--continue"},
	}}
	if got := strings.Join(h.Argv("do it", "", false), " "); got != "x -p do it" {
		t.Fatalf("no model: %q", got)
	}
	if got := strings.Join(h.Argv("do it", "m1", false), " "); got != "x -p do it --model m1" {
		t.Fatalf("with model: %q", got)
	}
	if got := strings.Join(h.Argv("do it", "m1", true), " "); got != "x -p do it --model m1 --continue" {
		t.Fatalf("resumed: %q", got)
	}
}
