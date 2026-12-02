// Package kimi is Moonshot AI's Kimi Code CLI, run with -p and
// --output-format stream-json.
package kimi

import (
	"embed"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(kimi{}) }

// DefaultModel is the model a run uses without -model. Kimi Code takes its
// default from a sign-in, which psts doesn't do, so it has none of its own.
const DefaultModel = "kimi-k3.1-pro"

type kimi struct{}

func (kimi) Spec() harness.Spec {
	return harness.Spec{
		Name:    "kimi",
		Build:   build,
		Version: []string{"kimi", "--version"},
		Auth: []harness.Auth{
			{Name: "api-key", Env: "MOONSHOT_API_KEY", Header: "Authorization", Upstream: "https://api.moonshot.ai", BaseURLEnv: "KIMI_MODEL_BASE_URL", BaseURLPath: "/v1"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Config, sessions and logs live in the state folder.
			"KIMI_CODE_HOME":         "/psts-state",
			"KIMI_DISABLE_TELEMETRY": "1",
		},
	}
}

// Command runs one prompt in print mode, which always runs in Kimi's
// "auto" permission mode (no approvals; --yolo is refused with -p). The
// model and provider come from KIMI_MODEL_* variables instead of a
// config.toml: KIMI_MODEL_BASE_URL is the meter, and the API key and model
// are mapped from the turn, so the command goes through sh. -C continues
// the last session in /workspace.
func (kimi) Command(t harness.Turn) []string {
	model := t.Model
	if model == "" {
		model = DefaultModel
	}
	script := `KIMI_MODEL_API_KEY="$MOONSHOT_API_KEY" KIMI_MODEL_NAME="$2" exec kimi --output-format stream-json`
	if t.Resume {
		script += ` -C`
	}
	script += ` -p "$1" </dev/null`
	return []string{"sh", "-c", script, "kimi", t.Prompt, model}
}

// Parse reads Kimi's stream-json output: Chat Completions shaped messages
// (an assistant message with its tool calls, then one tool message per
// result) and "meta" lines for the version, retries and the resume hint
// that ends a turn. Shell output and errors go to stderr as plain text.
func (kimi) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return plain(line)
	}
	var m struct {
		Role      string `json:"role"`
		Type      string `json:"type"`
		Content   string `json:"content"`
		Message   string `json:"message"`
		ToolCalls []struct {
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
		ErrorMessage string `json:"error_message"`
		NextAttempt  int    `json:"next_attempt"`
		MaxAttempts  int    `json:"max_attempts"`
	}
	if json.Unmarshal([]byte(line), &m) != nil {
		return nil
	}
	switch {
	case m.Role == "meta" && m.Type == "system.version":
		return []harness.Event{{Kind: harness.Start}}
	case m.Role == "meta" && m.Type == "session.resume_hint":
		return []harness.Event{{Kind: harness.Done}} // printed only after a completed turn
	case m.Role == "meta" && m.Type == "turn.step.retrying":
		return []harness.Event{{Kind: harness.Info, Text: "retrying: " + m.ErrorMessage}}
	case m.Role == "" && m.Type == "error": // e.g. the session is busy in another kimi
		return []harness.Event{{Kind: harness.Info, Text: m.Message}, {Kind: harness.Done, Failed: true}}
	case m.Role == "assistant":
		var out []harness.Event
		if strings.TrimSpace(m.Content) != "" {
			out = append(out, harness.Event{Kind: harness.Say, Text: m.Content})
		}
		for _, c := range m.ToolCalls {
			out = append(out, tool(c.Function.Name, c.Function.Arguments))
		}
		return out
	case m.Role == "tool":
		// The stream drops the result's error flag, so failures are read
		// from the text of the tools that fail most.
		if toolFailed.MatchString(m.Content) {
			return []harness.Event{{Kind: harness.ToolError}}
		}
	}
	return nil
}

var toolFailed = regexp.MustCompile(`(?m)^Command (failed with exit code: \d+|killed by timeout)|^old_string not found in `)

// tool is a tool call as the feed shows it.
func tool(name, args string) harness.Event {
	var a struct {
		Command     string `json:"command"`
		Path        string `json:"path"`
		Pattern     string `json:"pattern"`
		URL         string `json:"url"`
		Query       string `json:"query"`
		Description string `json:"description"`
	}
	json.Unmarshal([]byte(args), &a)
	e := harness.Event{Kind: harness.Tool, Tool: name}
	switch {
	case name == "Bash":
		e.Detail, e.Shell = a.Command, a.Command
	case a.Pattern != "":
		e.Detail = a.Pattern
		if a.Path != "" && a.Path != "." {
			e.Detail += " in " + harness.Workspace(a.Path)
		}
	case a.Path != "":
		e.Detail = harness.Workspace(a.Path)
	case a.URL != "":
		e.Detail = a.URL
	case a.Query != "":
		e.Detail = a.Query
	case a.Description != "": // Agent
		e.Detail = a.Description
	case name == "TodoList":
		e.Detail = "updated the plan"
	}
	return e
}

// plain reads a stderr line: a failed turn ends with "error: …", and
// warnings are worth showing. The rest is the live output of shell
// commands, which their tool results repeat.
func plain(line string) []harness.Event {
	switch {
	case strings.HasPrefix(line, "error: "):
		return []harness.Event{{Kind: harness.Info, Text: line}, {Kind: harness.Done, Failed: true}}
	case strings.HasPrefix(line, "Warning: "), strings.HasPrefix(line, "Error: "):
		return []harness.Event{{Kind: harness.Info, Text: line}}
	}
	return nil
}
