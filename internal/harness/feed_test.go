package harness

import (
	"reflect"
	"testing"
)

func TestClaudeFeed(t *testing.T) {
	h := Harness{Config: Config{Feed: "claude-stream-json"}}
	for line, want := range map[string][]string{
		`{"type":"system","subtype":"init","model":"claude-sonnet"}`: {"session started · claude-sonnet"},
		`{"type":"assistant","message":{"content":[{"type":"text","text":"Adding a check\nmore"},{"type":"tool_use","name":"Edit","input":{"file_path":"/workspace/main.go","old_string":"a\nb","new_string":"a\nb\nc"}}]}}`: {`"Adding a check …"`, "Edit  main.go  +3 −2"},
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`:                                                                                                 {"Bash  go test ./..."},
		`{"type":"user","message":{"content":[{"type":"tool_result","is_error":true}]}}`:                                                                                                                                     {"↳ tool error"},
		`{"type":"result","num_turns":23,"total_cost_usd":1.844}`:                                                                                                                                                            {"done · 23 turns · $1.84"},
		`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hm"}]}}`:                                                                                                                                   nil,
		`plain text`: {"plain text"},
	} {
		if got := h.FeedLines(line); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", line, got, want)
		}
	}
}
