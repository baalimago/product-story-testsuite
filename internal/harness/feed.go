package harness

import (
	"fmt"
	"strings"
)

// FeedLines turns one line of the harness's output into lines for the live
// activity feed: what the agent reads, edits and runs, and what it says.
func FeedLines(h Harness, line string) []string {
	var out []string
	for _, e := range h.Parse(line) {
		if s := feedLine(e); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func feedLine(e Event) string {
	switch e.Kind {
	case Start:
		if e.Model == "" {
			return "session started"
		}
		return "session started · " + e.Model
	case Say:
		if t := FirstLine(e.Text); t != "" {
			return `"` + t + `"`
		}
	case Tool:
		name := strings.TrimSpace(e.Tool)
		if e.Detail == "" {
			return name
		}
		return fmt.Sprintf("%-5s %s", name, FirstLine(e.Detail))
	case ToolError:
		return "↳ tool error"
	case Done:
		var parts []string
		if e.Turns > 0 {
			parts = append(parts, fmt.Sprintf("%d turns", e.Turns))
		}
		if e.CostUSD > 0 {
			parts = append(parts, fmt.Sprintf("$%.2f", e.CostUSD))
		}
		s := strings.Join(append([]string{"done"}, parts...), " · ")
		if e.Failed {
			s = "stopped with an error · " + s
		}
		return s
	case Info:
		return strings.TrimSpace(e.Text)
	}
	return ""
}

// FirstLine is s's first line, with " …" when there is more.
func FirstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i]) + " …"
	}
	return s
}

// Lines counts the lines in s, for "+3 −2" edit summaries.
func Lines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(strings.TrimSuffix(s, "\n"), "\n") + 1
}

// Workspace drops the /workspace/ prefix from a path in the container.
func Workspace(path string) string {
	return strings.TrimPrefix(strings.TrimPrefix(path, "/workspace/"), "/workspace")
}
