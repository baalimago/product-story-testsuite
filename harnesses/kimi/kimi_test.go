package kimi

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// The testdata is Kimi Code CLI 2.8.1's output (-p, --output-format
// stream-json, stdout and stderr merged) against scripted model servers:
// tools.jsonl calls Write, a failing Bash, a failing Edit, Glob, Grep, Read
// and TodoList; resume.jsonl is a turn and then -C continuing it;
// failed.txt is a turn whose model server was down.
func feed(t *testing.T, file string) ([]string, harness.Result) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(kimi{}, l)...)
	}
	return got, harness.Read(kimi{}, string(b))
}

func TestFeed(t *testing.T) {
	got, r := feed(t, "tools.jsonl")
	want := []string{
		"session started",
		`"step Write"`,
		"Write main.go",
		`"step Bash"`,
		"Bash  go version && false",
		"↳ tool error",
		`"step Edit"`,
		"Edit  main.go",
		"↳ tool error",
		`"step Glob"`,
		"Glob  **/*.go",
		`"step Grep"`,
		"Grep  package main",
		`"step Read"`,
		"Read  main.go",
		`"step TodoList"`,
		"TodoList updated the plan",
		`"All done. …"`,
		"done",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r.Reported || r.Failed {
		t.Fatalf("kimi reports no cost, so psts prices it; the turn completed: %+v", r)
	}
}

func TestResume(t *testing.T) {
	got, r := feed(t, "resume.jsonl")
	want := []string{
		"session started",
		"Bash  echo hi > f.txt && ls",
		`"All done: wrote f.txt"`,
		"done",
		"session started",
		`"All done: wrote f.txt"`,
		"done",
	}
	if !reflect.DeepEqual(got, want) || r.Failed {
		t.Fatalf("got\n%q\nwant\n%q\n%+v", got, want, r)
	}
}

func TestFailed(t *testing.T) {
	got, r := feed(t, "failed.txt")
	want := []string{
		"session started",
		"error: failed to run prompt: Prompt turn ended with reason: failed",
		"stopped with an error · done",
	}
	if !reflect.DeepEqual(got, want) || !r.Failed {
		t.Fatalf("got\n%q\nwant\n%q\n%+v", got, want, r)
	}
}

// Shapes from the stream-json writer in Kimi Code 2.8.1 that the scripted
// servers don't produce.
func TestOtherLines(t *testing.T) {
	for line, want := range map[string][]string{
		`{"role":"meta","type":"turn.step.retrying","failed_attempt":1,"next_attempt":2,"max_attempts":5,"delay_ms":1000,"error_name":"APIStatusError","error_message":"429 rate limited","status_code":429}`: {"retrying: 429 rate limited"},
		`{"type":"error","code":"SESSION_OCCUPIED","message":"Session is in use by another client."}`:                                                                                                         {"Session is in use by another client.", "stopped with an error · done"},
		`{"role":"tool","tool_call_id":"c","content":"Command killed by timeout (2m)"}`:                                                                                                                       {"↳ tool error"},
		`{"role":"assistant","tool_calls":[{"type":"function","id":"c","function":{"name":"FetchURL","arguments":"{\"url\":\"https://example.com\"}"}}]}`:                                                     {"FetchURL https://example.com"},
		`{"role":"assistant","tool_calls":[{"type":"function","id":"c","function":{"name":"Agent","arguments":"{\"description\":\"explore the specs\",\"prompt\":\"…\"}"}}]}`:                                 {"Agent explore the specs"},
		`Warning: print background policy failed: x`: {"Warning: print background policy failed: x"},
		`PASS ok github.com/x 0.1s`:                  nil,
	} {
		if got := harness.FeedLines(kimi{}, line); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", line, got, want)
		}
	}
}

func TestCommand(t *testing.T) {
	argv := kimi{}.Command(harness.Turn{Prompt: "do it", Model: "kimi-k3", Resume: true})
	if argv[0] != "sh" || argv[4] != "do it" || argv[5] != "kimi-k3" {
		t.Fatalf("%q", argv)
	}
	for _, want := range []string{`KIMI_MODEL_API_KEY="$MOONSHOT_API_KEY"`, `KIMI_MODEL_NAME="$2"`, "--output-format stream-json", ` -C -p "$1"`} {
		if !strings.Contains(argv[2], want) {
			t.Errorf("script lacks %s: %s", want, argv[2])
		}
	}
	first := kimi{}.Command(harness.Turn{Prompt: "x"})
	if strings.Contains(first[2], " -C") || first[5] != DefaultModel {
		t.Errorf("first turn, default model: %q", first)
	}
}
