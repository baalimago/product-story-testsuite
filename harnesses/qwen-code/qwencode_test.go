package qwencode

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// testdata is Qwen Code 0.29.2's stream-json output, run through the meter
// against a scripted Chat Completions server: tools.jsonl calls write_file,
// read_file, edit, grep_search and a failing run_shell_command, then
// replies; resume.jsonl is the next turn with --continue; unreachable.jsonl
// is a turn whose provider is down.
func feed(t *testing.T, name string) ([]string, harness.Result) {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(qwenCode{}, l)...)
	}
	return got, harness.Read(qwenCode{}, string(b))
}

func TestFeed(t *testing.T) {
	got, r := feed(t, "tools.jsonl")
	want := []string{
		"session started · qwen3.7-max",
		"write_file main.go  +3",
		"read_file main.go",
		"edit  main.go  +3 −1",
		"grep_search println",
		"run_shell_command exit 3",
		"↳ tool error",
		`"Built main.go. …"`,
		"done · 6 turns",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r.Reported || r.Failed || r.Turns != 6 {
		t.Fatalf("qwen code reports no cost, so psts prices it: %+v", r)
	}
}

func TestResume(t *testing.T) {
	got, _ := feed(t, "resume.jsonl")
	want := []string{"session started · qwen3.7-max", `"Built main.go. …"`, "done · 1 turns"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestUnreachable(t *testing.T) {
	got, r := feed(t, "unreachable.jsonl")
	if n := len(got); n < 2 || !strings.HasPrefix(got[n-2], "turn failed: [API Error: 502") || got[n-1] != "stopped with an error · done · 1 turns" {
		t.Fatalf("%q", got)
	}
	if !r.Failed {
		t.Fatalf("%+v", r)
	}
}

func TestShellTool(t *testing.T) {
	ev := qwenCode{}.Parse(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"run_shell_command","input":{"command":"go test ./..."}}]}}`)
	if len(ev) != 1 || ev[0].Shell != "go test ./..." {
		t.Fatalf("%+v", ev)
	}
}

func TestCommand(t *testing.T) {
	got := qwenCode{}.Command(harness.Turn{Prompt: "do it", Model: "qwen3.8-max", Resume: true})
	want := []string{"qwen", "--yolo", "--output-format", "stream-json", "--auth-type", "openai", "--model", "qwen3.8-max", "--continue", "do it"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%q", got)
	}
	if got := (qwenCode{}).Command(harness.Turn{Prompt: "x"}); len(got) != 7 {
		t.Fatalf("first turn, default model: %q", got)
	}
}
