package site

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/app"
)

// What search engines, link previews and AI agents get: the page's name and
// summary, the share image, robots.txt, sitemap.xml, llms.txt and a Markdown
// copy of the page (index.md) with the leaderboard as a table, since the
// page draws its results with JavaScript that crawlers don't run.

// URL is where the site is served; -url on psts site overrides it.
const URL = "https://product-story-testsuite.wasmer.app"

const (
	// Name is the benchmark's name in titles, previews and structured data.
	Name = "Product Story Testsuite"
	// Title is the page's <title> and the title of its link previews.
	Title = Name + ": coding agent cost leaderboard"
	// Summary is the page's meta description and the text of its previews.
	Summary = "What coding agents cost to keep one API alive through a story of changing releases, by language, model and harness. Hidden tests grade every release."
)

// Entry is one line of the leaderboard: a language, model, harness and
// harness version, averaged over its complete runs, as the page ranks it.
type Entry struct {
	Lang, Model, Harness, HarnessVersion string
	Runs, Complete                       int
	Rank                                 int     // 0 without a complete run
	Passed, Cost, Tokens, Hours          float64 // means over complete runs
}

// Board is the leaderboard of each story (newest first), ranked like the
// page: most releases passed, ties to the cheaper; entries without a
// complete run last.
func (s Site) Board() [][]Entry {
	out := make([][]Entry, len(s.Tracks))
	for i, t := range s.Tracks {
		by := map[string]*Entry{}
		var keys []string
		for _, r := range s.Runs {
			if r.Track != t.Key {
				continue
			}
			k := strings.Join([]string{r.Lang, r.Model, r.Harness, r.HarnessVersion}, "|")
			e := by[k]
			if e == nil {
				e = &Entry{Lang: r.Lang, Model: r.Model, Harness: r.Harness, HarnessVersion: r.HarnessVersion}
				by[k] = e
				keys = append(keys, k)
			}
			e.Runs++
			if r.Complete {
				e.Complete++
				e.Passed += float64(r.Passed)
				e.Cost += r.Cost
				e.Tokens += float64(r.Tokens)
				e.Hours += r.Hours
			}
		}
		es := make([]Entry, 0, len(keys))
		for _, k := range keys {
			e := *by[k]
			if n := float64(e.Complete); n > 0 {
				e.Passed, e.Cost, e.Tokens, e.Hours = e.Passed/n, e.Cost/n, e.Tokens/n, e.Hours/n
			}
			es = append(es, e)
		}
		sort.SliceStable(es, func(a, b int) bool {
			x, y := es[a], es[b]
			if (x.Complete == 0) != (y.Complete == 0) {
				return y.Complete == 0
			}
			if x.Passed != y.Passed {
				return x.Passed > y.Passed
			}
			if x.Cost != y.Cost {
				return x.Cost < y.Cost
			}
			return strings.Join([]string{x.Lang, x.Model, x.HarnessVersion}, "|") < strings.Join([]string{y.Lang, y.Model, y.HarnessVersion}, "|")
		})
		for j, rank := range es {
			if rank.Complete > 0 {
				es[j].Rank = j + 1
			}
		}
		out[i] = es
	}
	return out
}

func (s Site) langName(k string) string {
	for _, l := range s.Langs {
		if l.Key == k {
			return l.Name
		}
	}
	return k
}

func harnessName(h string) string {
	if h == "claude-code" {
		return "Claude Code"
	}
	return h
}

// money matches the page: $0.42, $12.30, $130.
func money(v float64) string {
	if v >= 100 {
		return fmt.Sprintf("$%.0f", math.Round(v))
	}
	return fmt.Sprintf("$%.2f", v)
}

func tokens(v float64) string {
	switch {
	case v >= 1e6:
		return fmt.Sprintf("%.1fM", v/1e6)
	case v >= 1e3:
		return fmt.Sprintf("%.0fk", v/1e3)
	}
	return fmt.Sprintf("%.0f", v)
}

// writeSEO writes everything beside index.html that isn't the page itself.
func writeSEO(dir string, s Site) error {
	for _, a := range []string{"og.png", "favicon.svg", "favicon.ico", "favicon-32.png", "apple-touch-icon.png", "icon-192.png", "icon-512.png", "site.webmanifest"} {
		b, err := assets.ReadFile("assets/" + a)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, a), b, 0o644); err != nil {
			return err
		}
	}
	md := markdown(s)
	files := map[string]string{
		"robots.txt":    robots(s),
		"sitemap.xml":   sitemap(s),
		"llms.txt":      llms(s),
		"index.md":      md,
		"llms-full.txt": md,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (s Site) base() string { return strings.TrimRight(s.URL, "/") + "/" }

// robots welcomes every crawler, AI search and training crawlers included:
// the point of the site is to be read and cited.
func robots(s Site) string {
	return "# Everyone is welcome, search engines and AI crawlers alike.\n" +
		"User-agent: *\nAllow: /\n\n" +
		"Sitemap: " + s.base() + "sitemap.xml\n"
}

func sitemap(s Site) string {
	day := s.Generated.Format("2006-01-02")
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, p := range []string{"", "index.md", "llms.txt"} {
		fmt.Fprintf(&b, "  <url><loc>%s%s</loc><lastmod>%s</lastmod></url>\n", s.base(), p, day)
	}
	b.WriteString("</urlset>\n")
	return b.String()
}

// llms is the llms.txt index (llmstxt.org): what the site is in a few
// lines, then links to the Markdown copy, the data and the method.
func llms(s Site) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n> %s\n\n", Name, Summary)
	fmt.Fprintf(&b, "%s Every release is graded by hidden black-box HTTP tests and, from 1.1.0, a load test that gates speed; failing releases get up to %d fix rounds with a failure report. Each run records tokens, dollars at list price, agent time and build/run compute per release. Runs are only compared within one story (same prompts, session policy, database and speed gate).\n\n", lede(s), s.Setup.Rounds)
	fmt.Fprintf(&b, "Benchmark v%s, built %s from %d runs.\n\n", app.Version, s.Generated.Format("2 January 2006"), len(s.Runs))
	b.WriteString("## Leaderboard\n\n")
	fmt.Fprintf(&b, "- [Leaderboard and method in Markdown](%sindex.md): every story's ranked entries, the release story and how a run is graded\n", s.base())
	fmt.Fprintf(&b, "- [Interactive leaderboard](%s): the same with charts and filters (needs JavaScript)\n\n", s.base())
	b.WriteString("## Data\n\n")
	fmt.Fprintf(&b, "- [site.json](%ssite.json): every run, release by release, as the page draws it\n", s.base())
	fmt.Fprintf(&b, "- [runs.csv](%sdata/runs.csv): one row per run\n", s.base())
	fmt.Fprintf(&b, "- [versions.csv](%sdata/versions.csv): one row per run and release\n\n", s.base())
	b.WriteString("## Method\n\n")
	for _, d := range []struct{ path, what string }{
		{"README.md", "overview and the release story"},
		{"docs/HARNESS.md", "how a run takes an agent through the story"},
		{"docs/RESULTS.md", "what a run records"},
		{"docs/SITE.md", "how the leaderboard compares runs"},
		{"docs/TESTS.md", "the hidden test suite"},
	} {
		fmt.Fprintf(&b, "- [%s](%s/blob/main/%s): %s\n", d.path, s.Repo, d.path, d.what)
	}
	b.WriteString("\n## Optional\n\n")
	fmt.Fprintf(&b, "- [Source code](%s): the suite, specs and archived runs (Go)\n", s.Repo)
	return b.String()
}

func lede(s Site) string {
	return fmt.Sprintf("A coding agent builds a dog daycare API from an OpenAPI spec, then lives through %d releases of a product owner changing their mind.", len(s.Releases))
}

// markdown is the page as Markdown, for agents and anything that doesn't
// run the page's script: questions as headings, each answered straight away.
func markdown(s Site) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n\n", Name, Summary)
	fmt.Fprintf(&b, "Last updated %s · benchmark v%s · %d runs · %s\n\n", s.Generated.Format("2 January 2006"), app.Version, len(s.Runs), s.base())
	b.WriteString("## What is the Product Story Testsuite?\n\n")
	fmt.Fprintf(&b, "%s Hidden tests grade every release. It measures what each language, model and agent harness costs to keep up: tokens, dollars, agent time and compute, and how many releases it gets through.\n\n", lede(s))
	b.WriteString("## How is a release graded?\n\n")
	st := s.Setup
	steps := []string{
		"**Spec:** the agent gets the new OpenAPI spec and its changelog, nothing else.",
		fmt.Sprintf("**Agent:** works in its own container (%s CPU) and changes the code however it likes.", st.AgentCPUs),
		"**Build:** the code is built in a fresh container.",
		fmt.Sprintf("**Start:** the service runs on %s CPU and %s memory%s.", st.ServiceCPUs, st.ServiceMemory, map[bool]string{true: " with Postgres", false: ""}[st.Database]),
		"**Hidden tests:** black-box HTTP tests the agent never sees" + map[bool]string{true: "; the service is killed with -9 halfway to check it keeps its data.", false: "."}[st.Database],
		fmt.Sprintf("**Load:** %d requests a second; a service that times out (%g ms) fails the release.", st.BenchRate, st.TimeoutMs),
		fmt.Sprintf("**Fix rounds:** a failing release sends the agent a failure report, up to %d times.", st.Rounds),
		"**Next release:** same code, same data.",
	}
	for i, x := range steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, x)
	}
	b.WriteString("\n## Which language, model and harness does best?\n\n")
	b.WriteString("Ranked by releases passed (mean of complete runs), ties to the cheaper. Cost is dollars at list price for a whole run. Stories differ in prompts, session policy and gates, so each has its own table.\n\n")
	for i, es := range s.Board() {
		t := s.Tracks[i]
		fmt.Fprintf(&b, "### Story: %s\n\n", t.Label)
		fmt.Fprintf(&b, "%d releases, %s → %s.\n\n", len(t.Versions), first(t.Versions), last(t.Versions))
		b.WriteString("| Rank | Language | Model | Harness | Runs | Releases passed | Cost per run | Tokens per run | Agent hours |\n")
		b.WriteString("|---:|---|---|---|---:|---:|---:|---:|---:|\n")
		for _, e := range es {
			r := "–"
			passed, cost, tok, hours := "stopped early", "–", "–", "–"
			if e.Rank > 0 {
				r = fmt.Sprint(e.Rank)
				passed = fmt.Sprintf("%.3g/%d", e.Passed, len(t.Versions))
				cost, tok, hours = money(e.Cost), tokens(e.Tokens), fmt.Sprintf("%.1f", e.Hours)
			}
			runs := fmt.Sprint(e.Complete)
			if e.Runs > e.Complete {
				runs += fmt.Sprintf(" (+%d stopped)", e.Runs-e.Complete)
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s %s | %s | %s | %s | %s | %s |\n", r, s.langName(e.Lang), modelName(e.Model), harnessName(e.Harness), e.HarnessVersion, runs, passed, cost, tok, hours)
		}
		b.WriteString("\n")
	}
	b.WriteString("## What changes in each release?\n\n")
	for _, r := range s.Releases {
		fmt.Fprintf(&b, "- **%s** (%s): %s\n", r.Version, r.Kind, strings.TrimSpace(r.Intro))
	}
	b.WriteString("\n## Where is the data?\n\n")
	fmt.Fprintf(&b, "- [site.json](%ssite.json), [runs.csv](%sdata/runs.csv), [versions.csv](%sdata/versions.csv)\n", s.base(), s.base(), s.base())
	fmt.Fprintf(&b, "- Source, specs and every archived run: %s\n", s.Repo)
	return b.String()
}

func first(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[0]
}

func last(xs []string) string {
	if len(xs) == 0 {
		return ""
	}
	return xs[len(xs)-1]
}

// jsonLD is the page's structured data: the site, and the leaderboard as a
// Dataset with its downloads.
func jsonLD(s Site) template.JS {
	base := s.base()
	g := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{
				"@type": "WebSite", "@id": base + "#site", "url": base, "name": Name, "description": Summary,
				"inLanguage": "en",
			},
			map[string]any{
				"@type": "Dataset", "@id": base + "#dataset", "url": base, "name": Name + " leaderboard",
				"description":         Summary + " " + lede(s),
				"keywords":            []string{"coding agents", "AI coding benchmark", "LLM benchmark", "programming languages", "agent harness", "token cost", "OpenAPI", "Claude Code"},
				"dateModified":        s.Generated.Format("2006-01-02"),
				"version":             app.Version,
				"isAccessibleForFree": true,
				"creator":             map[string]any{"@type": "Person", "name": "baalimago", "url": "https://github.com/baalimago"},
				"isBasedOn":           s.Repo,
				"sameAs":              s.Repo,
				"variableMeasured":    []string{"releases passed", "cost in US dollars", "tokens", "agent hours", "build time", "fix rounds"},
				"distribution": []any{
					map[string]any{"@type": "DataDownload", "encodingFormat": "application/json", "contentUrl": base + "site.json"},
					map[string]any{"@type": "DataDownload", "encodingFormat": "text/csv", "contentUrl": base + "data/runs.csv"},
					map[string]any{"@type": "DataDownload", "encodingFormat": "text/csv", "contentUrl": base + "data/versions.csv"},
					map[string]any{"@type": "DataDownload", "encodingFormat": "text/markdown", "contentUrl": base + "index.md"},
				},
			},
		},
	}
	b, _ := json.Marshal(g) // escapes <, > and &, so it can't end the script
	return template.JS(b)
}
