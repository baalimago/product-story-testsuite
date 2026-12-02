package codex

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// testdata/exec.jsonl is codex-cli 0.173.0's output against a scripted
// model server (one shell call, then a reply), plus item shapes from its
// exec --json docs that the script doesn't produce.
func TestFeed(t *testing.T) {
	b, err := os.ReadFile("testdata/exec.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(codex{}, l)...)
	}
	want := []string{
		"session started",
		"Model metadata for `gpt-fake` not found. Defaulting to fallback metadata; this can degrade performance and cause issues.",
		"Shell echo hi > f.txt && ls",
		`"All done: wrote f.txt"`,
		"done",
		"Patch update main.go, add store.go",
		"Shell go test ./...",
		"↳ tool error",
		"Todo  updated the plan",
		"turn failed: stream disconnected",
		"stopped with an error · done",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r := harness.Read(codex{}, string(b)); r.Reported || !r.Failed {
		t.Fatalf("codex reports no cost, so psts prices it: %+v", r)
	}
}

func TestCommand(t *testing.T) {
	argv := codex{}.Command(harness.Turn{Prompt: "do it", Model: "gpt-5.5", Resume: true})
	if argv[0] != "sh" || argv[4] != "do it" || argv[5] != "gpt-5.5" {
		t.Fatalf("%q", argv)
	}
	for _, want := range []string{"--json", "--dangerously-bypass-approvals-and-sandbox", `-m "$2"`, `resume --last "$1"`, `base_url=\"$OPENAI_BASE_URL\"`} {
		if !strings.Contains(argv[2], want) {
			t.Errorf("script lacks %s: %s", want, argv[2])
		}
	}
	if s := (codex{}).Command(harness.Turn{Prompt: "x"})[2]; strings.Contains(s, "resume") || strings.Contains(s, "-m ") {
		t.Errorf("first turn, default model: %s", s)
	}
}

func TestUnwrap(t *testing.T) {
	for in, want := range map[string]string{
		`/bin/bash -lc 'echo hi'`:        "echo hi",
		`/bin/bash -lc 'echo '\''x'\'''`: "echo 'x'",
		`bash -lc "ls -la"`:              "ls -la",
		`go build`:                       "go build",
	} {
		if got := unwrap(in); got != want {
			t.Errorf("%s: %q", in, got)
		}
	}
}
