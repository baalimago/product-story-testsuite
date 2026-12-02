package site

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

//go:embed assets
var assets embed.FS

// Page is one page of the site.
type Page struct {
	File, Nav, Title string
}

// Pages are the site's pages, in navigation order.
var Pages = []Page{
	{"index.html", "Overview", "Product Story Testsuite"},
	{"story.html", "The story", "The story"},
	{"results.html", "Results", "Results"},
	{"method.html", "Method", "Method"},
}

type pageData struct {
	Site
	Page  Page
	Pages []Page
	CSS   template.CSS
	JS    template.JS
	Data  template.HTML
}

// Write renders every page into dir, with the site's data as site.json
// beside them. The pages carry their own CSS, scripts and data, so each
// one works on its own.
func Write(dir string, s Site) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	css, err := assets.ReadFile("assets/site.css")
	if err != nil {
		return err
	}
	js, err := assets.ReadFile("assets/site.js")
	if err != nil {
		return err
	}
	data, err := json.Marshal(chartData(s))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "site.json"), data, 0o644); err != nil {
		return err
	}
	// json.Marshal escapes <, > and &, so the data can't end the script.
	inlined := template.HTML(`<script type="application/json" id="psts-data">` + string(data) + `</script>`)
	for _, p := range Pages {
		t, err := template.New("").Funcs(funcs).ParseFS(assets, "assets/layout.html", "assets/parts.html", "assets/"+p.File)
		if err != nil {
			return fmt.Errorf("%s: %w", p.File, err)
		}
		var b bytes.Buffer
		pd := pageData{Site: s, Page: p, Pages: Pages, CSS: template.CSS(css), JS: template.JS(js), Data: inlined}
		if err := t.ExecuteTemplate(&b, "layout", pd); err != nil {
			return fmt.Errorf("%s: %w", p.File, err)
		}
		if err := os.WriteFile(filepath.Join(dir, p.File), b.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// chartData is what the page scripts draw from: per run and version, the
// metrics the charts can switch between. Missing values are null.
func chartData(s Site) map[string]any {
	type runJS struct {
		Name     string                `json:"name"`
		Label    string                `json:"label"`
		Lang     string                `json:"lang"`
		Slot     int                   `json:"slot"`
		Complete bool                  `json:"complete"`
		Status   []string              `json:"status"`
		Metrics  map[string][]*float64 `json:"metrics"`
	}
	type langJS struct {
		Key  string `json:"key"`
		Name string `json:"name"`
		Slot int    `json:"slot"`
	}
	var langs []langJS
	for _, l := range s.Langs {
		langs = append(langs, langJS{l.Key, l.Name, l.Slot})
	}
	var majors []int
	for i, r := range s.Releases {
		if r.Kind == "major" {
			majors = append(majors, i)
		}
	}
	var runs []runJS
	for _, r := range s.Runs {
		rj := runJS{Name: r.Name, Label: r.Label(), Lang: r.Language, Slot: r.Slot, Complete: r.Complete(), Metrics: map[string][]*float64{}}
		for _, c := range r.Cells {
			rj.Status = append(rj.Status, c.Status)
			reached := c.Status != "none"
			put := func(k string, v float64, ok bool) {
				if !ok || math.IsNaN(v) {
					rj.Metrics[k] = append(rj.Metrics[k], nil)
					return
				}
				v = math.Round(v*1000) / 1000
				rj.Metrics[k] = append(rj.Metrics[k], &v)
			}
			put("cum", c.CumCost, reached)
			put("cost", c.Cost, reached)
			put("tokens", float64(c.Tokens), reached)
			put("minutes", c.AgentSeconds/60, reached)
			put("fix", float64(c.FixRounds), reached)
			put("mem", float64(c.PeakMem)/(1<<20), reached && c.PeakMem > 0)
			put("p99", c.P99Mixed, reached)
		}
		runs = append(runs, rj)
	}
	return map[string]any{"versions": s.Versions, "majors": majors, "langs": langs, "runs": runs}
}

var funcs = template.FuncMap{
	"money":  money,
	"num":    num,
	"itoa":   itoa,
	"tokens": tokens,
	"mib":    func(b float64) string { return num(b/(1<<20)) + " MiB" },
	"mibi":   func(b int64) string { return num(float64(b)/(1<<20)) + " MiB" },
	"hours":  func(h float64) string { return num(h) + " h" },
	"inline": inline,
	"pct": func(a, b int) string {
		if b == 0 {
			return "0%"
		}
		return strconv.Itoa(int(math.Round(100*float64(a)/float64(b)))) + "%"
	},
	"width": func(a, b int) template.CSS {
		if b == 0 {
			return "width:0"
		}
		return template.CSS(fmt.Sprintf("width:%.2f%%", 100*float64(a)/float64(b)))
	},
	"nan":   math.IsNaN,
	"sub":   func(a, b int) int { return a - b },
	"short": func(s string) string { return strings.SplitN(s, "-", 2)[0] },
	"glyph": func(status string, fixes int) string {
		switch status {
		case "first":
			return "✓"
		case "fixed":
			return strconv.Itoa(fixes)
		case "slow":
			return "⏱"
		case "failed":
			return "✕"
		}
		return ""
	},
	"statusText": func(status string) string {
		return map[string]string{
			"first": "passed on the first try", "fixed": "passed after fix rounds",
			"slow": "tests pass, too slow under load", "failed": "tests still failing", "none": "not reached",
		}[status]
	},
	"fixes": func(n int) string {
		if n == 1 {
			return "1 fix round"
		}
		return strconv.Itoa(n) + " fix rounds"
	},
	"date": func(s Site) string { return s.Generated.Format("2 January 2006") },
}

func itoa(n int) string { return strconv.Itoa(n) }

func money(v float64) string {
	if math.IsNaN(v) {
		return "–"
	}
	if v >= 100 {
		return fmt.Sprintf("$%.0f", v)
	}
	return fmt.Sprintf("$%.2f", v)
}

// num prints a number with at most one decimal, and none when it is whole
// or large.
func num(v float64) string {
	if math.IsNaN(v) {
		return "–"
	}
	if v >= 100 || v == math.Trunc(v) {
		return strconv.FormatFloat(math.Round(v), 'f', -1, 64)
	}
	return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64)
}

func tokens(v float64) string {
	switch {
	case math.IsNaN(v):
		return "–"
	case v >= 1e6:
		return num(v/1e6) + "M"
	case v >= 1e3:
		return num(v/1e3) + "k"
	}
	return num(v)
}
