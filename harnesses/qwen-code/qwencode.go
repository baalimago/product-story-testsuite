// Package qwencode is Alibaba's Qwen Code CLI, run headless with
// --output-format stream-json against an OpenAI-compatible endpoint.
package qwencode

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(qwenCode{}) }

type qwenCode struct{}

func (qwenCode) Spec() harness.Spec {
	return harness.Spec{
		Name:    "qwen-code",
		Build:   build,
		Version: []string{"qwen", "--version"},
		Auth: []harness.Auth{
			// Alibaba Cloud Model Studio, international (Singapore), through
			// its OpenAI-compatible Chat Completions endpoint.
			{Name: "dashscope", Env: "DASHSCOPE_API_KEY", Header: "Authorization", Upstream: "https://dashscope-intl.aliyuncs.com/compatible-mode", BaseURLEnv: "OPENAI_BASE_URL", BaseURLPath: "/v1"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Settings, sessions and memory live in the state folder.
			"QWEN_HOME": "/psts-state",
			// Qwen Code reads the key from OPENAI_API_KEY whatever the
			// provider; it holds a dummy, the meter has the real one.
			"OPENAI_API_KEY": "psts-dummy-key",
			// The container is the sandbox; --yolo without one prints a
			// warning on every turn otherwise.
			"QWEN_CODE_SUPPRESS_YOLO_WARNING": "1",
		},
	}
}

func (qwenCode) Command(t harness.Turn) []string {
	args := []string{"qwen", "--yolo", "--output-format", "stream-json", "--auth-type", "openai"}
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.Resume {
		args = append(args, "--continue")
	}
	return append(args, t.Prompt)
}

// Parse reads Qwen Code's stream-json events, which follow Claude Code's:
// system/init, assistant and user messages with content blocks, and a
// result at the end. Qwen Code reports tokens but no cost.
func (qwenCode) Parse(line string) []harness.Event {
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
		NumTurns int64 `json:"num_turns"`
		IsError  bool  `json:"is_error"`
		Error    struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" {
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
		var out []harness.Event
		for _, c := range ev.Message.Content {
			if c.Type == "tool_result" && c.IsError {
				out = append(out, harness.Event{Kind: harness.ToolError})
			}
		}
		return out
	case "result":
		var out []harness.Event
		if ev.IsError && ev.Error.Message != "" {
			out = append(out, harness.Event{Kind: harness.Info, Text: "turn failed: " + harness.FirstLine(ev.Error.Message)})
		}
		return append(out, harness.Event{Kind: harness.Done, Turns: ev.NumTurns, Failed: ev.IsError})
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
	case "read_file":
		e.Detail = path
	case "write_file":
		e.Detail = path + fmt.Sprintf("  +%d", harness.Lines(str("content")))
	case "edit":
		e.Detail = path + fmt.Sprintf("  +%d −%d", harness.Lines(str("new_string")), harness.Lines(str("old_string")))
	case "notebook_edit":
		e.Detail = harness.Workspace(str("notebook_path"))
	case "run_shell_command":
		e.Shell = str("command")
		e.Detail = e.Shell
	case "grep_search", "glob":
		e.Detail = str("pattern")
	case "web_fetch":
		e.Detail = str("url")
	case "web_search", "tool_search":
		e.Detail = str("query")
	case "agent":
		e.Detail = str("description")
	case "skill":
		e.Detail = str("skill")
	case "todo_write":
		e.Tool, e.Detail = "Todo", "updated the plan"
	}
	return e
}
