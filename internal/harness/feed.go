package harness

import (
	"encoding/json"
	"fmt"
	"strings"
)

// feeds are the output formats FeedLines understands.
var feeds = map[string]func(string) []string{
	"":                   plainFeed,
	"claude-stream-json": claudeFeed,
}

// FeedLines turns one line of the harness's output into lines for the live
// activity feed: what the agent reads, edits and runs, and what it says.
func (h Harness) FeedLines(line string) []string {
	return feeds[h.Feed](line)
}

func plainFeed(line string) []string {
	if line = strings.TrimSpace(line); line == "" {
		return nil
	}
	return []string{line}
}

// claudeFeed reads Claude Code's --output-format stream-json events.
func claudeFeed(line string) []string {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return plainFeed(line)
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
		NumTurns int     `json:"num_turns"`
		Cost     float64 `json:"total_cost_usd"`
		IsError  bool    `json:"is_error"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" && ev.Model != "" {
			return []string{"session started · " + ev.Model}
		}
	case "assistant":
		var out []string
		for _, c := range ev.Message.Content {
			switch c.Type {
			case "text":
				if t := firstLine(c.Text); t != "" {
					out = append(out, `"`+t+`"`)
				}
			case "tool_use":
				out = append(out, toolLine(c.Name, c.Input))
			}
		}
		return out
	case "user":
		for _, c := range ev.Message.Content {
			if c.Type == "tool_result" && c.IsError {
				return []string{"↳ tool error"}
			}
		}
	case "result":
		s := fmt.Sprintf("done · %d turns", ev.NumTurns)
		if ev.Cost > 0 {
			s += fmt.Sprintf(" · $%.2f", ev.Cost)
		}
		if ev.IsError {
			s = "stopped with an error · " + s
		}
		return []string{s}
	}
	return nil
}

func toolLine(name string, raw json.RawMessage) string {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string {
		s, _ := in[k].(string)
		return s
	}
	path := strings.TrimPrefix(strings.TrimPrefix(str("file_path"), "/workspace/"), "/workspace")
	pad := fmt.Sprintf("%-5s ", name)
	switch name {
	case "Read":
		return pad + path
	case "Write":
		return pad + path + fmt.Sprintf("  +%d", lines(str("content")))
	case "Edit":
		return pad + path + fmt.Sprintf("  +%d −%d", lines(str("new_string")), lines(str("old_string")))
	case "MultiEdit":
		return pad + path
	case "Bash":
		return pad + firstLine(str("command"))
	case "Grep", "Glob":
		return pad + str("pattern")
	case "WebFetch":
		return pad + str("url")
	case "WebSearch":
		return pad + str("query")
	case "Task", "Agent":
		return pad + str("description")
	case "TodoWrite":
		return "Todo  updated the plan"
	}
	return strings.TrimSpace(name)
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i]) + " …"
	}
	return s
}

func lines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(s, "\n"), "\n") + 1
}
