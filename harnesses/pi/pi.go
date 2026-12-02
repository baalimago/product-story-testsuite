// Package pi is pi, the coding agent from badlogic/pi-mono
// (npm @mariozechner/pi-coding-agent), run with -p --mode json.
package pi

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(pi{}) }

type pi struct{}

// baseURLEnv carries the meter's URL into the container. pi reads base URLs
// only from its models.json, so Command writes that file from it.
const baseURLEnv = "PSTS_PI_BASE_URL"

// providers maps each auth mode to pi's name for the provider.
var providers = map[string]string{
	"anthropic": "anthropic",
	"openai":    "openai",
	"deepseek":  "deepseek",
}

func (pi) Spec() harness.Spec {
	return harness.Spec{
		Name:    "pi",
		Build:   build,
		Version: []string{"pi", "--version"},
		// The base URLs are pi's own defaults for each provider, with the
		// meter in front.
		Auth: []harness.Auth{
			{Name: "anthropic", Env: "ANTHROPIC_API_KEY", Header: "x-api-key", Upstream: "https://api.anthropic.com", BaseURLEnv: baseURLEnv},
			{Name: "openai", Env: "OPENAI_API_KEY", Header: "Authorization", Upstream: "https://api.openai.com", BaseURLEnv: baseURLEnv, BaseURLPath: "/v1"},
			{Name: "deepseek", Env: "DEEPSEEK_API_KEY", Header: "Authorization", Upstream: "https://api.deepseek.com", BaseURLEnv: baseURLEnv},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Settings, models.json and sessions live in the state folder.
			"PI_CODING_AGENT_DIR": "/psts-state",
			// No version check or install telemetry.
			"PI_OFFLINE":   "1",
			"PI_TELEMETRY": "0",
		},
	}
}

// Command points pi's provider at the meter through models.json, then runs
// one prompt in json mode. pi streams every token as a message_update line
// carrying the whole message so far (and tool output likewise), which grows
// the log with the square of a message's length; those lines are dropped,
// as the complete message follows in message_end. pi has no approvals or
// sandbox of its own, so there is nothing to turn off.
//
// Without -model pi picks its default model for the one provider whose key
// is set in the container.
func (pi) Command(t harness.Turn) []string {
	provider := providers[t.Auth.Name]
	if provider == "" {
		provider = "anthropic"
	}
	script := `mkdir -p "$PI_CODING_AGENT_DIR" && ` +
		`printf '{"providers":{"%s":{"baseUrl":"%s"}}}\n' "$2" "$` + baseURLEnv + `" > "$PI_CODING_AGENT_DIR/models.json" || exit 1
{ pi --mode json -p`
	if t.Model != "" {
		script += ` --provider "$2" --model "$3"`
	}
	if t.Resume {
		script += ` --continue`
	}
	script += ` "$1" </dev/null; echo $? > /tmp/psts-pi-exit; } | grep --line-buffered -v -e '^{"type":"message_update"' -e '^{"type":"tool_execution_update"'
exit "$(cat /tmp/psts-pi-exit)"`
	return []string{"sh", "-c", script, "pi", t.Prompt, provider, t.Model}
}

type message struct {
	Role    string `json:"role"`
	Model   string `json:"model"`
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason   string `json:"stopReason"`
	ErrorMessage string `json:"errorMessage"`
}

// Parse reads pi's json mode events: the session header, finished
// messages, tool executions and the agent_end summary.
func (pi) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return harness.Plain(line) // stderr: warnings such as an unknown model id
	}
	var ev struct {
		Type     string          `json:"type"`
		Message  message         `json:"message"`
		Messages []message       `json:"messages"`
		ToolName string          `json:"toolName"`
		Args     json.RawMessage `json:"args"`
		IsError  bool            `json:"isError"`
		// compaction_start, auto_retry_start
		Reason       string `json:"reason"`
		Attempt      int    `json:"attempt"`
		MaxAttempts  int    `json:"maxAttempts"`
		ErrorMessage string `json:"errorMessage"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "session":
		// The model isn't known until the first reply; agent_end names it.
		return []harness.Event{{Kind: harness.Start}}
	case "message_end":
		m := ev.Message
		if m.Role != "assistant" {
			return nil
		}
		var out []harness.Event
		for _, c := range m.Content {
			if c.Type == "text" && strings.TrimSpace(c.Text) != "" {
				out = append(out, harness.Event{Kind: harness.Say, Text: c.Text})
			}
		}
		if m.StopReason == "error" && m.ErrorMessage != "" {
			out = append(out, harness.Event{Kind: harness.Info, Text: "model error: " + m.ErrorMessage})
		}
		return out
	case "tool_execution_start":
		return []harness.Event{tool(ev.ToolName, ev.Args)}
	case "tool_execution_end":
		if ev.IsError {
			return []harness.Event{{Kind: harness.ToolError}}
		}
	case "auto_retry_start":
		return []harness.Event{{Kind: harness.Info, Text: fmt.Sprintf("retrying (%d/%d): %s", ev.Attempt, ev.MaxAttempts, harness.FirstLine(ev.ErrorMessage))}}
	case "compaction_start":
		return []harness.Event{{Kind: harness.Info, Text: "compacting the context (" + ev.Reason + ")"}}
	case "agent_end":
		// pi prices each message from its own model table, and gives a
		// model it doesn't know the rates of its provider's default model,
		// so its cost isn't used: psts prices the meter's tokens.
		e := harness.Event{Kind: harness.Done, Models: map[string]float64{}}
		var last *message
		for i, m := range ev.Messages {
			if m.Role != "assistant" {
				continue
			}
			e.Turns++
			if m.Model != "" {
				e.Models[m.Model] = 0
			}
			last = &ev.Messages[i]
		}
		e.Failed = last == nil || last.StopReason == "error" || last.StopReason == "aborted"
		return []harness.Event{e}
	}
	return nil
}

func tool(name string, raw json.RawMessage) harness.Event {
	var in struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Command string `json:"command"`
		Pattern string `json:"pattern"`
		Edits   []struct {
			OldText string `json:"oldText"`
			NewText string `json:"newText"`
		} `json:"edits"`
	}
	_ = json.Unmarshal(raw, &in)
	e := harness.Event{Kind: harness.Tool, Tool: name}
	path := harness.Workspace(in.Path)
	switch name {
	case "read", "ls":
		e.Detail = path
	case "write":
		e.Detail = path + fmt.Sprintf("  +%d", harness.Lines(in.Content))
	case "edit":
		var added, removed int
		for _, ed := range in.Edits {
			added += harness.Lines(ed.NewText)
			removed += harness.Lines(ed.OldText)
		}
		e.Detail = path + fmt.Sprintf("  +%d −%d", added, removed)
	case "bash":
		e.Shell = in.Command
		e.Detail = in.Command
	case "grep", "find":
		e.Detail = in.Pattern
	}
	return e
}
