// Package codex is OpenAI's Codex CLI, run with codex exec --json.
package codex

import (
	"embed"
	"encoding/json"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(codex{}) }

type codex struct{}

func (codex) Spec() harness.Spec {
	return harness.Spec{
		Name:    "codex",
		Build:   build,
		Version: []string{"codex", "--version"},
		Auth: []harness.Auth{
			{Name: "api-key", Env: "OPENAI_API_KEY", Header: "Authorization", Upstream: "https://api.openai.com", BaseURLEnv: "OPENAI_BASE_URL", BaseURLPath: "/v1"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Sessions, memories and logs live in the state folder.
			"CODEX_HOME": "/psts-state",
		},
	}
}

// Command runs codex exec against a provider of psts's own, pointed at
// the meter: the built-in OpenAI provider talks WebSocket to the
// Responses API, which the meter can't count, while a custom provider
// streams over plain HTTP. The base URL comes from the environment, so
// the command goes through sh.
func (codex) Command(t harness.Turn) []string {
	script := `exec codex exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check ` +
		`-c model_provider=psts -c model_providers.psts.name=psts ` +
		`-c "model_providers.psts.base_url=\"$OPENAI_BASE_URL\"" ` +
		`-c model_providers.psts.env_key=OPENAI_API_KEY -c model_providers.psts.wire_api=responses ` +
		`-c check_for_update_on_startup=false`
	if t.Model != "" {
		script += ` -m "$2"`
	}
	if t.Resume {
		script += ` resume --last`
	}
	script += ` "$1" </dev/null`
	return []string{"sh", "-c", script, "codex", t.Prompt, t.Model}
}

// Parse reads codex exec --json events: thread and turn events, and items
// (agent messages, commands, file changes, tool calls) as they start and
// complete. Items are shown when they complete.
func (codex) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return nil // stderr is logs and warnings
	}
	var ev struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Error   struct {
			Message string `json:"message"`
		} `json:"error"`
		Item struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Message  string `json:"message"`
			Command  string `json:"command"`
			ExitCode *int   `json:"exit_code"`
			Status   string `json:"status"`
			Changes  []struct {
				Path string `json:"path"`
				Kind string `json:"kind"`
			} `json:"changes"`
			Server string `json:"server"`
			Tool   string `json:"tool"`
			Query  string `json:"query"`
		} `json:"item"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "thread.started":
		return []harness.Event{{Kind: harness.Start}}
	case "turn.completed":
		return []harness.Event{{Kind: harness.Done}}
	case "turn.failed":
		return []harness.Event{{Kind: harness.Info, Text: "turn failed: " + ev.Error.Message}, {Kind: harness.Done, Failed: true}}
	case "error":
		return []harness.Event{{Kind: harness.Info, Text: ev.Message}}
	case "item.completed":
	default:
		return nil
	}
	it := ev.Item
	switch it.Type {
	case "agent_message":
		return []harness.Event{{Kind: harness.Say, Text: it.Text}}
	case "command_execution":
		cmd := unwrap(it.Command)
		out := []harness.Event{{Kind: harness.Tool, Tool: "Shell", Detail: cmd, Shell: cmd}}
		if it.Status == "failed" || (it.ExitCode != nil && *it.ExitCode != 0) {
			out = append(out, harness.Event{Kind: harness.ToolError})
		}
		return out
	case "file_change":
		var paths []string
		for _, c := range it.Changes {
			paths = append(paths, c.Kind+" "+harness.Workspace(c.Path))
		}
		out := []harness.Event{{Kind: harness.Tool, Tool: "Patch", Detail: strings.Join(paths, ", ")}}
		if it.Status == "failed" {
			out = append(out, harness.Event{Kind: harness.ToolError})
		}
		return out
	case "mcp_tool_call":
		out := []harness.Event{{Kind: harness.Tool, Tool: "MCP", Detail: it.Server + "." + it.Tool}}
		if it.Status == "failed" {
			out = append(out, harness.Event{Kind: harness.ToolError})
		}
		return out
	case "web_search":
		return []harness.Event{{Kind: harness.Tool, Tool: "WebSearch", Detail: it.Query}}
	case "todo_list":
		return []harness.Event{{Kind: harness.Tool, Tool: "Todo", Detail: "updated the plan"}}
	case "error":
		return []harness.Event{{Kind: harness.Info, Text: it.Message}}
	}
	return nil
}

// unwrap drops the shell Codex wraps commands in: /bin/bash -lc '<cmd>'.
func unwrap(cmd string) string {
	for _, p := range []string{"/bin/bash -lc ", "bash -lc ", "/bin/sh -c ", "sh -c "} {
		if rest, ok := strings.CutPrefix(cmd, p); ok {
			if len(rest) >= 2 && rest[0] == '\'' && rest[len(rest)-1] == '\'' {
				return strings.ReplaceAll(rest[1:len(rest)-1], `'\''`, `'`)
			}
			if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
				return rest[1 : len(rest)-1]
			}
			return rest
		}
	}
	return cmd
}
