package deepseek

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// testdata/headless.jsonl is dsh 0.2.2-rc.5's `dsh headless --json` output
// (stdout and stderr) against a scripted Messages server, from Command's
// own script: a first turn (todo, write, edit, read, grep, glob, a shell
// command exiting 1, a read of a missing file, then a reply), a resumed
// turn, a turn the provider refused (HTTP 400), and an unknown session id.
// The scratch working directory is rewritten to /workspace.
func TestFeed(t *testing.T) {
	b, err := os.ReadFile("testdata/headless.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range strings.Split(string(b), "\n") {
		got = append(got, harness.FeedLines(deepseek{}, l)...)
	}
	want := []string{
		"session started",
		`"Running todo_write"`, "Todo  updated the plan",
		`"Running write"`, "Write main.go  +3",
		`"Running edit"`, "Edit  main.go  +3 −1",
		`"Running read"`, "Read  main.go",
		`"Running grep"`, "Grep  println",
		`"Running glob"`, "Glob  **/*.go",
		`"Running bash"`, "Bash  ls -la && false", "↳ tool error",
		`"Running read"`, "Read  missing.go", "↳ tool error",
		`"Built the server. …"`,
		"done",
		"session started", `"All done."`, "done",
		"session started", "turn failed: Model Not Exist", "stopped with an error · done",
		"dsh: INVALID_REQUEST: Model Not Exist",
		`session "session-nope" does not exist; omit --session-id to start a new Session`, "stopped with an error · done",
		`dsh: session "session-nope" does not exist; omit --session-id to start a new Session`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if r := harness.Read(deepseek{}, string(b)); r.Reported || !r.Failed {
		t.Fatalf("dsh reports no cost, so psts prices it: %+v", r)
	}
}

func TestShellTool(t *testing.T) {
	evs := deepseek{}.Parse(`{"type":"tool_call","callId":"c","tool":"bash","input":{"command":"go test ./...","description":"test"}}`)
	if len(evs) != 1 || evs[0].Shell != "go test ./..." || evs[0].Tool != "Bash" {
		t.Fatalf("%+v", evs)
	}
	if evs := (deepseek{}).Parse(`{"type":"tool_result","callId":"c","status":"completed","result":"ok\n[exit code: 0]"}`); evs != nil {
		t.Fatalf("exit 0 is no error: %+v", evs)
	}
}

func TestCommand(t *testing.T) {
	argv := deepseek{}.Command(harness.Turn{Prompt: "do it", Model: "deepseek-v4-pro", Resume: true})
	if argv[0] != "sh" || argv[3] != "dsh" || argv[4] != "do it" || argv[5] != "deepseek-v4-pro" {
		t.Fatalf("%q", argv)
	}
	s := argv[2]
	for _, want := range []string{"set -- --patch /tmp/psts-dsh-model.yml", "--json --permission-mode danger-full-access --approval-policy never", `--session-id "${s##*/}"`, `exec dsh headless "$@" -- "$p"`} {
		if !strings.Contains(s, want) {
			t.Errorf("script lacks %s: %s", want, s)
		}
	}
	if strings.Index(s, "--patch") > strings.Index(s, "--json") {
		t.Errorf("--patch is a launcher flag and must come first: %s", s)
	}
	if s := (deepseek{}).Command(harness.Turn{Prompt: "x"})[2]; strings.Contains(s, "session-id") || strings.Contains(s, "--patch") {
		t.Errorf("first turn, default model: %s", s)
	}
}

func TestSpec(t *testing.T) {
	if err := harness.Check(deepseek{}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEEPSEEK_API_KEY", "sk-test")
	a, key, err := harness.PickAuth(deepseek{}, "")
	if err != nil || a.Header != "x-api-key" || key != "sk-test" || a.BaseURLEnv != "DEEPSEEK_BASE_URL" {
		t.Fatalf("%+v %q %v", a, key, err)
	}
}
