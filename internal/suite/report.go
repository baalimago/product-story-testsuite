package suite

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Group is a set of failures that share a root cause.
type Group struct {
	Key     string   `json:"key"`
	Kind    string   `json:"kind"`
	Count   int      `json:"count"`
	Tests   []string `json:"tests"`
	Example Failure  `json:"example"`
	// sameRule is false once failures with different spec rules join the
	// group, in which case no single rule explains it.
	sameRule bool
}

// Summary is the machine-readable outcome of a run.
type Summary struct {
	Version string   `json:"version"`
	Total   int      `json:"total"`
	Passed  int      `json:"passed"`
	Failed  int      `json:"failed"`
	Groups  []Group  `json:"groups"`
	Results []Result `json:"results"`
}

var kindOrder = map[string]int{KindTransport: 0, KindStatus: 1, KindBody: 2, KindContract: 3, KindHarness: 4}

// Summarise groups failures by root cause. Groups are ordered by kind, then
// by how many tests they affect, so the most damaging problem comes first.
func Summarise(v Version, results []Result) Summary {
	s := Summary{Version: v.String(), Total: len(results), Results: results}
	byKey := map[string]*Group{}
	for _, r := range results {
		if r.Passed {
			s.Passed++
		} else {
			s.Failed++
		}
		for _, f := range r.Failures {
			g, ok := byKey[f.GroupKey]
			if !ok {
				g = &Group{Key: f.GroupKey, Kind: f.Kind, Example: f, sameRule: true}
				byKey[f.GroupKey] = g
			} else if g.Example.Rule != f.Rule {
				g.sameRule = false
			}
			g.Count++
			if len(g.Tests) == 0 || g.Tests[len(g.Tests)-1] != r.ID {
				g.Tests = append(g.Tests, r.ID)
			}
		}
	}
	for _, g := range byKey {
		s.Groups = append(s.Groups, *g)
	}
	sort.Slice(s.Groups, func(i, j int) bool {
		a, b := s.Groups[i], s.Groups[j]
		if kindOrder[a.Kind] != kindOrder[b.Kind] {
			return kindOrder[a.Kind] < kindOrder[b.Kind]
		}
		if len(a.Tests) != len(b.Tests) {
			return len(a.Tests) > len(b.Tests)
		}
		return a.Key < b.Key
	})
	return s
}

// WriteReport renders the summary as a Markdown bug list for the agent.
// maxGroups caps how many distinct problems are shown (0 = all).
func WriteReport(w io.Writer, s Summary, maxGroups int) {
	fmt.Fprintf(w, "# Test report for version %s\n\n", s.Version)
	fmt.Fprintf(w, "%d of %d tests passed.", s.Passed, s.Total)
	if s.Failed == 0 {
		fmt.Fprintln(w, " Nothing to fix.")
		return
	}
	fmt.Fprintf(w, " %d distinct problems, most damaging first.\n\n", len(s.Groups))
	shown := s.Groups
	if maxGroups > 0 && len(shown) > maxGroups {
		shown = shown[:maxGroups]
	}
	for i, g := range shown {
		f := g.Example
		fmt.Fprintf(w, "## %d. %s\n\n", i+1, f.Message)
		if len(g.Tests) > 1 {
			fmt.Fprintf(w, "Seen %d times across %d tests.\n\n", g.Count, len(g.Tests))
		}
		if f.Rule != "" && g.sameRule {
			fmt.Fprintf(w, "**Spec:** %s\n\n", f.Rule)
		}
		if f.Request != nil {
			fmt.Fprintf(w, "**Request:**\n\n```\n%s\n```\n\n", f.Request)
		}
		if f.Expected != "" {
			fmt.Fprintf(w, "**Expected:** %s\n\n", inline(f.Expected))
		}
		if f.Actual != "" {
			fmt.Fprintf(w, "**Actual:**\n\n```\n%s\n```\n\n", f.Actual)
		}
		if f.Detail != "" {
			fmt.Fprintf(w, "**Detail:** %s\n\n", f.Detail)
		}
		fmt.Fprintf(w, "**Tests:** %s\n\n", strings.Join(trimList(g.Tests, 8), ", "))
	}
	if len(shown) < len(s.Groups) {
		fmt.Fprintf(w, "…and %d more distinct problems not shown. Fix the ones above first.\n", len(s.Groups)-len(shown))
	}
}

func inline(s string) string {
	if strings.Contains(s, "\n") {
		return "\n\n```\n" + s + "\n```"
	}
	return "`" + s + "`"
}

func trimList(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	out := append([]string{}, xs[:n]...)
	return append(out, fmt.Sprintf("and %d more", len(xs)-n))
}

// WriteSetupFailure renders a report for a run that never reached the tests,
// because the workspace could not be built or started.
func WriteSetupFailure(w io.Writer, version, step, msg, log string) {
	fmt.Fprintf(w, "# Test report for version %s\n\n", version)
	fmt.Fprintf(w, "No tests ran: the %s step failed.\n\n", step)
	fmt.Fprintf(w, "## 1. %s\n\n", msg)
	if strings.TrimSpace(log) != "" {
		fmt.Fprintf(w, "**Output:**\n\n```\n%s\n```\n\n", strings.TrimRight(log, "\n"))
	}
	fmt.Fprintln(w, "The workspace must contain an executable `build.sh` that builds the service and an executable `start.sh` that starts it listening on `$PORT`. Both run in a fresh container from the language image, with the workspace mounted at `/workspace`.")
}
