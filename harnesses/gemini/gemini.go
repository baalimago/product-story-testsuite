// Package gemini is Google's Gemini CLI, run headless with -p and
// --output-format stream-json.
package gemini

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(gemini{}) }

type gemini struct{}

func (gemini) Spec() harness.Spec {
	return harness.Spec{
		Name:    "gemini",
		Build:   build,
		Version: []string{"gemini", "--version"},
		Auth: []harness.Auth{
			{Name: "api-key", Env: "GEMINI_API_KEY", Header: "x-goog-api-key", Upstream: "https://generativelanguage.googleapis.com", BaseURLEnv: "GOOGLE_GEMINI_BASE_URL"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Settings, sessions and memory live in /psts-state/.gemini.
			"GEMINI_CLI_HOME": "/psts-state",
			"NO_COLOR":        "1",
		},
	}
}

// settings picks API-key auth (headless mode needs an auth type set) and
// turns off what would reach Google other than through the meter. Written
// on the first turn only, so the agent's own changes to it survive.
const settings = `{"security":{"auth":{"selectedType":"gemini-api-key"},"folderTrust":{"enabled":false}},` +
	`"general":{"enableAutoUpdate":false,"enableAutoUpdateNotification":false},` +
	`"privacy":{"usageStatisticsEnabled":false}}`

func (gemini) Command(t harness.Turn) []string {
	script := `mkdir -p "$GEMINI_CLI_HOME/.gemini" && ` +
		`{ [ -f "$GEMINI_CLI_HOME/.gemini/settings.json" ] || printf '%s' '` + settings + `' > "$GEMINI_CLI_HOME/.gemini/settings.json"; } && ` +
		`exec gemini -p "$1" --output-format stream-json --yolo --skip-trust`
	if t.Model != "" {
		script += ` -m "$2"`
	}
	if t.Resume {
		script += ` --resume latest`
	}
	script += ` </dev/null`
	return []string{"sh", "-c", script, "gemini", t.Prompt, t.Model}
}

// Parse reads stream-json events. Assistant text streams as deltas, a few
// words each, which the feed leaves out; tool calls and the result carry
// the rest.
func (gemini) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return nil // stderr: startup notices
	}
	var ev struct {
		Type       string         `json:"type"`
		Model      string         `json:"model"`
		Role       string         `json:"role"`
		Content    string         `json:"content"`
		Delta      bool           `json:"delta"`
		ToolName   string         `json:"tool_name"`
		Parameters map[string]any `json:"parameters"`
		Status     string         `json:"status"`
		Message    string         `json:"message"`
		Error      struct {
			Message string `json:"message"`
		} `json:"error"`
		Stats struct {
			ToolCalls int64          `json:"tool_calls"`
			Models    map[string]any `json:"models"`
		} `json:"stats"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "init":
		return []harness.Event{{Kind: harness.Start, Model: ev.Model}}
	case "message":
		if ev.Role == "assistant" && !ev.Delta && strings.TrimSpace(ev.Content) != "" {
			return []harness.Event{{Kind: harness.Say, Text: ev.Content}}
		}
	case "tool_use":
		return []harness.Event{tool(ev.ToolName, ev.Parameters)}
	case "tool_result":
		if ev.Status != "" && ev.Status != "success" {
			return []harness.Event{{Kind: harness.ToolError}}
		}
	case "error":
		msg := ev.Message
		if msg == "" {
			msg = ev.Error.Message
		}
		return []harness.Event{{Kind: harness.Info, Text: msg}}
	case "result":
		e := harness.Event{Kind: harness.Done, Failed: ev.Status != "success"}
		if len(ev.Stats.Models) > 0 {
			e.Models = map[string]float64{} // named; psts prices them
			for m := range ev.Stats.Models {
				e.Models[m] = 0
			}
		}
		out := []harness.Event{e}
		if e.Failed && ev.Error.Message != "" {
			out = append([]harness.Event{{Kind: harness.Info, Text: ev.Error.Message}}, out...)
		}
		return out
	}
	return nil
}

func tool(name string, in map[string]any) harness.Event {
	str := func(k string) string {
		s, _ := in[k].(string)
		return s
	}
	e := harness.Event{Kind: harness.Tool, Tool: name}
	path := harness.Workspace(str("file_path"))
	switch name {
	case "run_shell_command":
		e.Tool, e.Shell = "Shell", str("command")
		e.Detail = e.Shell
	case "read_file":
		e.Tool, e.Detail = "Read", path
	case "write_file":
		e.Tool, e.Detail = "Write", path+fmt.Sprintf("  +%d", harness.Lines(str("content")))
	case "replace":
		e.Tool, e.Detail = "Edit", path+fmt.Sprintf("  +%d −%d", harness.Lines(str("new_string")), harness.Lines(str("old_string")))
	case "glob", "grep_search", "search_file_content":
		e.Tool, e.Detail = "Grep", str("pattern")
	case "list_directory":
		e.Tool, e.Detail = "List", harness.Workspace(str("dir_path"))
	case "google_web_search":
		e.Tool, e.Detail = "WebSearch", str("query")
	case "web_fetch":
		e.Tool, e.Detail = "WebFetch", str("prompt")
	case "write_todos":
		e.Tool, e.Detail = "Todo", "updated the plan"
	}
	return e
}
