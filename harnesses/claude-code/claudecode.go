// Package claudecode is Anthropic's Claude Code, run with -p and
// --output-format stream-json.
package claudecode

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(claudeCode{}) }

type claudeCode struct{}

func (claudeCode) Spec() harness.Spec {
	const upstream = "https://api.anthropic.com"
	return harness.Spec{
		Name:    "claude-code",
		Build:   build,
		Version: []string{"claude", "--version"},
		Auth: []harness.Auth{
			{Name: "api-key", Env: "ANTHROPIC_API_KEY", Header: "x-api-key", Upstream: upstream, BaseURLEnv: "ANTHROPIC_BASE_URL"},
			{Name: "subscription", Env: "CLAUDE_CODE_OAUTH_TOKEN", Header: "Authorization", Upstream: upstream, BaseURLEnv: "ANTHROPIC_BASE_URL"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			"DISABLE_AUTOUPDATER": "1",
			// Claude Code allows --dangerously-skip-permissions as root
			// only in a sandbox.
			"IS_SANDBOX":        "1",
			"CLAUDE_CONFIG_DIR": "/psts-state",
		},
	}
}

func (claudeCode) Command(t harness.Turn) []string {
	args := []string{"claude", "-p", t.Prompt, "--output-format", "stream-json", "--verbose", "--dangerously-skip-permissions"}
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.Resume {
		args = append(args, "--continue")
	}
	return args
}

// Parse reads Claude Code's stream-json events.
func (claudeCode) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return harness.Plain(line)
	}
	var ev struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
		Model   string `json:"model"`
		Message struct {
			Content []struct {
				Type    string          `json:"type"`
				Text    string          `json:"text"`
				Name    string          `json:"name"`
				Input   json.RawMessage `json:"input"`
				IsError bool            `json:"is_error"`
			} `json:"content"`
		} `json:"message"`
		NumTurns   int64   `json:"num_turns"`
		Cost       float64 `json:"total_cost_usd"`
		IsError    bool    `json:"is_error"`
		ModelUsage map[string]struct {
			CostUSD float64 `json:"costUSD"`
		} `json:"modelUsage"`
		// With --continue the totals above are the session's so far; this
		// is the part this command added.
		Since map[string]struct {
			CostUSD float64 `json:"costUSD"`
		} `json:"model_usage_since_last_result"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" && ev.Model != "" {
			return []harness.Event{{Kind: harness.Start, Model: ev.Model}}
		}
	case "assistant":
		var out []harness.Event
		for _, c := range ev.Message.Content {
			switch c.Type {
			case "text":
				if strings.TrimSpace(c.Text) != "" {
					out = append(out, harness.Event{Kind: harness.Say, Text: c.Text})
				}
			case "tool_use":
				out = append(out, tool(c.Name, c.Input))
			}
		}
		return out
	case "user":
		for _, c := range ev.Message.Content {
			if c.Type == "tool_result" && c.IsError {
				return []harness.Event{{Kind: harness.ToolError}}
			}
		}
	case "result":
		e := harness.Event{Kind: harness.Done, CostUSD: ev.Cost, Turns: ev.NumTurns, Failed: ev.IsError}
		usage := ev.ModelUsage
		if ev.Since != nil {
			usage, e.CostUSD = ev.Since, 0
			for _, u := range ev.Since {
				e.CostUSD += u.CostUSD
			}
		}
		if len(usage) > 0 {
			e.Models = map[string]float64{}
			for m, u := range usage {
				e.Models[m] = u.CostUSD
			}
		}
		return []harness.Event{e}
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
	path := harness.Workspace(str("file_path"))
	switch name {
	case "Read", "MultiEdit":
		e.Detail = path
	case "Write":
		e.Detail = path + fmt.Sprintf("  +%d", harness.Lines(str("content")))
	case "Edit":
		e.Detail = path + fmt.Sprintf("  +%d −%d", harness.Lines(str("new_string")), harness.Lines(str("old_string")))
	case "Bash":
		e.Shell = str("command")
		e.Detail = e.Shell
	case "Grep", "Glob":
		e.Detail = str("pattern")
	case "WebFetch":
		e.Detail = str("url")
	case "WebSearch":
		e.Detail = str("query")
	case "Task", "Agent":
		e.Detail = str("description")
	case "TodoWrite":
		e.Tool, e.Detail = "Todo", "updated the plan"
	}
	return e
}
