// Package deepseek is DeepSeek Harness (dsh), DeepSeek's own agent
// harness, run with its headless profile and --json.
package deepseek

import (
	"embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(deepseek{}) }

type deepseek struct{}

func (deepseek) Spec() harness.Spec {
	return harness.Spec{
		Name:    "deepseek",
		Build:   build,
		Version: []string{"dsh", "--version"},
		Auth: []harness.Auth{
			// dsh talks to DeepSeek's Anthropic-compatible Messages API and
			// sends the key in x-api-key; it appends /v1/messages to the
			// base URL.
			{Name: "api-key", Env: "DEEPSEEK_API_KEY", Header: "x-api-key", Upstream: "https://api.deepseek.com/anthropic", BaseURLEnv: "DEEPSEEK_BASE_URL"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Profiles, settings and sessions live in the state folder.
			"DSH_HOME": "/psts-state",
			// Full access sandbox and no approvals: the container is the
			// sandbox. The headless profile reads this for its defaults.
			"DSH_PERMISSION_MODE": "danger-full-access",
			// No session logs to DeepSeek's OpenTelemetry collector.
			"DSH_TELEMETRY_DISABLED": "1",
		},
	}
}

// Command runs one task with the headless profile. A model other than the
// profile's default (deepseek-flash) goes in as a patch overlay, written by
// the script. dsh resumes by session id only, so a resumed turn picks the
// newest session in the state folder.
func (deepseek) Command(t harness.Turn) []string {
	// --patch is the launcher's flag and goes before the profile's own.
	script := `p=$1 m=$2; set --`
	if t.Model != "" {
		script += `; printf -- '- id: agent-default-model\n  config:\n    provider: deepseek-official\n    model: "%s"\n' "$m" >/tmp/psts-dsh-model.yml` +
			`; set -- --patch /tmp/psts-dsh-model.yml`
	}
	script += `; set -- "$@" --json --permission-mode danger-full-access --approval-policy never`
	if t.Resume {
		script += `; s=$(ls -td "$DSH_HOME"/sessions/*/session-* 2>/dev/null | head -n 1)` +
			`; if [ -n "$s" ]; then set -- "$@" --session-id "${s##*/}"; fi`
	}
	script += `; exec dsh headless "$@" -- "$p" </dev/null`
	return []string{"sh", "-c", script, "dsh", t.Prompt, t.Model}
}

var exitCode = regexp.MustCompile(`\[exit code: (-?\d+)\]\s*$`)

// Parse reads dsh headless --json events: session, status, text, thinking,
// tool_call, tool_result, final and error. stderr carries only "dsh:"
// diagnostics in this mode, shown as they are.
func (deepseek) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return harness.Plain(line)
	}
	var ev struct {
		Type    string          `json:"type"`
		Text    string          `json:"text"`
		Tool    string          `json:"tool"`
		Input   json.RawMessage `json:"input"`
		Status  string          `json:"status"`
		Result  string          `json:"result"`
		Message string          `json:"message"`
		Reason  *struct {
			Kind  string `json:"kind"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"reason"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "session":
		// The model isn't in the stream; the meter records it.
		return []harness.Event{{Kind: harness.Start}}
	case "text":
		if strings.TrimSpace(ev.Text) != "" {
			return []harness.Event{{Kind: harness.Say, Text: ev.Text}}
		}
	case "tool_call":
		return []harness.Event{tool(ev.Tool, ev.Input)}
	case "tool_result":
		// A shell command that exits non-zero still "completed"; its
		// result ends in "[exit code: N]".
		m := exitCode.FindStringSubmatch(ev.Result)
		if ev.Status == "error" || (m != nil && m[1] != "0") {
			return []harness.Event{{Kind: harness.ToolError}}
		}
	case "final":
		if ev.Reason != nil && ev.Reason.Kind == "completed" {
			return []harness.Event{{Kind: harness.Done}}
		}
		e := harness.Event{Kind: harness.Done, Failed: true}
		if ev.Reason != nil && ev.Reason.Error.Message != "" {
			return []harness.Event{{Kind: harness.Info, Text: "turn failed: " + ev.Reason.Error.Message}, e}
		}
		return []harness.Event{e}
	case "error":
		// Raised outside a turn; the stream ends without a final event.
		return []harness.Event{{Kind: harness.Info, Text: ev.Message}, {Kind: harness.Done, Failed: true}}
	}
	return nil
}

func tool(name string, raw json.RawMessage) harness.Event {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string {
		s, _ := in[k].(string)
		return s
	}
	e := harness.Event{Kind: harness.Tool, Tool: name}
	if name != "" {
		e.Tool = strings.ToUpper(name[:1]) + name[1:]
	}
	path := harness.Workspace(str("file_path"))
	switch name {
	case "read":
		e.Detail = path
	case "write":
		e.Detail = path + fmt.Sprintf("  +%d", harness.Lines(str("content")))
	case "edit":
		e.Detail = path + fmt.Sprintf("  +%d −%d", harness.Lines(str("new_string")), harness.Lines(str("old_string")))
	case "bash":
		e.Shell = str("command")
		e.Detail = e.Shell
	case "grep", "glob":
		e.Detail = str("pattern")
	case "web_fetch":
		e.Tool, e.Detail = "WebFetch", str("url")
	case "web_search":
		e.Tool, e.Detail = "WebSearch", str("query")
	case "subagent", "subagent_fork":
		e.Tool, e.Detail = "Subagent", str("description")
	case "todo_write":
		e.Tool, e.Detail = "Todo", "updated the plan"
	}
	return e
}
