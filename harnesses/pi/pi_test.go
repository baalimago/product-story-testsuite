package pi

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// The testdata is pi 0.73.1's output, run through Command, against
// scripted model servers behind the psts meter:
//
//   - anthropic.jsonl: a resumed session (-model claude-opus-5-5, which pi
//     doesn't know yet, hence its warning) that writes, runs, edits and
//     reads, with failing tools, then replies.
//   - openai.jsonl: one shell call over the Responses API, then a reply.
//   - model-error.jsonl: a turn whose model call fails, plus the
//     auto_retry_start and compaction_start shapes from pi's json mode
//     docs, which the scripts don't produce.
func feed(t *testing.T, name string) (string, []string) {
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(pi{}, l)...)
	}
	return string(b), got
}

func TestFeedAnthropic(t *testing.T) {
	log, got := feed(t, "anthropic.jsonl")
	want := []string{
		`Warning: Model "claude-opus-5-5" not found for provider "anthropic". Using custom model id.`,
		"session started",
		`"Writing a file first. …"`,
		"write hello.txt  +2",
		"bash  cat hello.txt && go version",
		"edit  hello.txt  +2 −1",
		"read  missing.txt",
		"↳ tool error",
		`"All done."`,
		"done · 5 turns",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	r := harness.Read(pi{}, log)
	if r.Reported || r.Failed || r.Turns != 5 || !reflect.DeepEqual(r.Models, map[string]float64{"claude-opus-5-5": 0}) {
		t.Fatalf("%+v", r)
	}
}

func TestFeedOpenAI(t *testing.T) {
	log, got := feed(t, "openai.jsonl")
	want := []string{
		"session started",
		"bash  echo hi > f.txt && ls",
		`"All done: wrote f.txt"`,
		"done · 2 turns",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r := harness.Read(pi{}, log); r.Failed || r.Turns != 2 || len(r.Models) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestFeedModelError(t *testing.T) {
	log, got := feed(t, "model-error.jsonl")
	want := []string{
		"session started",
		"model error: UnrecognizedClientException: The security token included in the request is invalid.",
		"retrying (1/3): overloaded_error: Overloaded",
		"compacting the context (threshold)",
		"stopped with an error · done · 1 turns",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r := harness.Read(pi{}, log); !r.Failed {
		t.Fatalf("%+v", r)
	}
}

// A bash call carries its command as Shell,
// so psts report can classify it.
func TestToolShell(t *testing.T) {
	e := tool("bash", []byte(`{"command":"go test ./..."}`))
	if e.Shell != "go test ./..." || e.Tool != "bash" {
		t.Fatalf("%+v", e)
	}
}

func TestCommand(t *testing.T) {
	h := pi{}
	if err := harness.Check(h); err != nil {
		t.Fatal(err)
	}
	auth := func(name string) harness.Auth {
		for _, a := range h.Spec().Auth {
			if a.Name == name {
				return a
			}
		}
		t.Fatalf("no auth %s", name)
		return harness.Auth{}
	}
	got := h.Command(harness.Turn{Prompt: "do it", Model: "gpt-5.5", Resume: true, Auth: auth("openai")})
	if len(got) != 7 || got[0] != "sh" || got[3] != "pi" || got[4] != "do it" || got[5] != "openai" || got[6] != "gpt-5.5" {
		t.Fatalf("%q", got)
	}
	for _, want := range []string{`"$PSTS_PI_BASE_URL"`, `pi --mode json -p --provider "$2" --model "$3" --continue "$1"`, `message_update`} {
		if !strings.Contains(got[2], want) {
			t.Errorf("script lacks %s:\n%s", want, got[2])
		}
	}
	got = h.Command(harness.Turn{Prompt: "p", Auth: auth("anthropic")})
	if !strings.Contains(got[2], `pi --mode json -p "$1"`) || got[5] != "anthropic" {
		t.Fatalf("default model, new session:\n%s", got[2])
	}
}
