package gemini

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// testdata/stream.jsonl is Gemini CLI 0.72.0's output against a scripted
// model server (one shell call, then a reply), plus event shapes from its
// docs that the script doesn't produce.
func TestFeed(t *testing.T) {
	b, err := os.ReadFile("testdata/stream.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(gemini{}, l)...)
	}
	want := []string{
		"session started · gemini-fake",
		"Shell echo hi > f.txt && ls",
		"done",
		"Edit  main.go  +3 −2",
		"↳ tool error",
		`"Summary of the change"`,
		"Loop detected",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	r := harness.Read(gemini{}, string(b))
	if r.Reported || r.Failed {
		t.Fatalf("no cost reported, not failed: %+v", r)
	}
	if _, ok := r.Models["gemini-fake-001"]; !ok {
		t.Fatalf("models: %v", r.Models)
	}
}

func TestCommand(t *testing.T) {
	argv := gemini{}.Command(harness.Turn{Prompt: "do it", Model: "gemini-3.5-flash", Resume: true})
	if argv[0] != "sh" || argv[4] != "do it" || argv[5] != "gemini-3.5-flash" {
		t.Fatalf("%q", argv)
	}
	for _, want := range []string{`-p "$1"`, "--output-format stream-json", "--yolo", `-m "$2"`, "--resume latest", `"selectedType":"gemini-api-key"`} {
		if !strings.Contains(argv[2], want) {
			t.Errorf("script lacks %s: %s", want, argv[2])
		}
	}
	if s := (gemini{}).Command(harness.Turn{Prompt: "x"})[2]; strings.Contains(s, "--resume") || strings.Contains(s, "-m ") {
		t.Errorf("first turn, default model: %s", s)
	}
}
