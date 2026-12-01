package report

import (
	"fmt"
	"html/template"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/status"
)

// WriteHTML renders the comparison page.
func WriteHTML(w io.Writer, d Data) error {
	langs := languages(d.Runs)
	versions := allVersions(d.Runs)
	page := pageData{Generated: time.Now().UTC().Format("2006-01-02 15:04 UTC")}
	for i, l := range langs {
		page.Languages = append(page.Languages, legendItem{Name: l, Slot: i%8 + 1})
	}
	for _, r := range d.Runs {
		page.Runs = append(page.Runs, runRow{
			Label: label(r), Slot: slot(langs, r.Language),
			Passed:   fmt.Sprintf("%d/%d", r.VersionsPassed, len(r.Versions)),
			Tokens:   status.Count(r.TokensTotal),
			Cost:     money(r.HarnessCostUSD),
			Agent:    status.Duration(secs(r.AgentSeconds)),
			AgentCPU: status.Duration(secs(r.AgentCPUSeconds)),
			Lines:    status.Count(lastLines(r)),
			Crashes:  fmt.Sprint(r.ServiceCrashes),
			Stopped:  r.Stopped,
		})
	}

	bars := []struct {
		title string
		value func(results.Run) float64
		fmt   func(float64) string
	}{
		{"Tokens, whole run", func(r results.Run) float64 { return float64(r.TokensTotal) }, countF},
		{"Agent time, whole run", func(r results.Run) float64 { return r.AgentSeconds }, durF},
		{"Agent CPU time, whole run", func(r results.Run) float64 { return r.AgentCPUSeconds }, durF},
		{"Cost reported by the harness (USD)", func(r results.Run) float64 { return r.HarnessCostUSD }, money},
	}
	for _, b := range bars {
		var items []bar
		for _, r := range d.Runs {
			items = append(items, bar{label(r), slot(langs, r.Language), b.value(r)})
		}
		page.Bars = append(page.Bars, barChart(b.title, items, b.fmt))
	}

	lines := []lineSpec{
		{"Tokens so far, by spec version", func(v results.Version) float64 { return float64(v.TokensTotal) }, countF, true},
		{"Tokens per spec version", func(v results.Version) float64 { return float64(v.TokensTotal) }, countF, false},
		{"Agent time per spec version", func(v results.Version) float64 { return v.AgentSeconds }, durF, false},
		{"Fix rounds needed", func(v results.Version) float64 { return float64(v.FixRounds) }, plainF, false},
		{"Tests passed on the first try (%)", func(v results.Version) float64 {
			if v.TestsTotal == 0 {
				return math.NaN()
			}
			return 100 * float64(v.FirstTryPassed) / float64(v.TestsTotal)
		}, plainF, false},
		{"Lines in the workspace", func(v results.Version) float64 { return float64(v.WorkspaceLines) }, countF, false},
		{"Build time", func(v results.Version) float64 { return v.BuildSeconds }, durF, false},
		{"Service peak memory", func(v results.Version) float64 { return float64(v.ServicePeakMem) }, bytesF, false},
		{"Service crashes during tests or benchmarks", func(v results.Version) float64 { return float64(v.ServiceCrashes) }, plainF, false},
	}
	// Benchmarks: per scenario, how slow the slowest 1% of requests were and
	// how much CPU the service spent per request.
	for _, sc := range scenarios(d.Runs) {
		find := func(v results.Version) (results.Bench, bool) {
			for _, b := range v.Bench {
				if b.Scenario == sc {
					return b, true
				}
			}
			return results.Bench{}, false
		}
		lines = append(lines,
			lineSpec{"Benchmark " + sc + ": p99 latency (ms)", func(v results.Version) float64 {
				if b, ok := find(v); ok {
					return b.P99Ms
				}
				return math.NaN()
			}, plainF, false},
			lineSpec{"Benchmark " + sc + ": service CPU per request (ms)", func(v results.Version) float64 {
				if b, ok := find(v); ok && b.Requests > 0 && b.CPUSeconds > 0 {
					return 1000 * b.CPUSeconds / float64(b.Requests)
				}
				return math.NaN()
			}, plainF, false},
		)
	}
	for _, l := range lines {
		var ss []series
		for _, r := range d.Runs {
			s := series{Name: label(r), Slot: slot(langs, r.Language), Y: make([]float64, len(versions))}
			byVersion := map[string]results.Version{}
			for _, v := range r.Versions {
				byVersion[v.Version] = v
			}
			sum := 0.0
			for i, ver := range versions {
				v, ok := byVersion[ver]
				if !ok {
					s.Y[i] = math.NaN()
					continue
				}
				y := l.value(v)
				if l.cumulative {
					sum += y
					y = sum
				}
				s.Y[i] = y
			}
			ss = append(ss, s)
		}
		page.Lines = append(page.Lines, lineChart(l.title, versions, ss, l.fmt))
	}
	return pageTmpl.Execute(w, page)
}

// lineSpec is one chart across the spec versions.
type lineSpec struct {
	title      string
	value      func(results.Version) float64
	fmt        func(float64) string
	cumulative bool
}

type pageData struct {
	Generated string
	Languages []legendItem
	Runs      []runRow
	Bars      []template.HTML
	Lines     []template.HTML
}

type legendItem struct {
	Name string
	Slot int
}

type runRow struct {
	Label, Passed, Tokens, Cost, Agent, AgentCPU, Lines, Crashes, Stopped string
	Slot                                                                  int
}

type bar struct {
	Label string
	Slot  int
	Value float64
}

type series struct {
	Name string
	Slot int
	Y    []float64
}

const (
	chartW = 640
	padL   = 64
	padR   = 16
	padT   = 12
	padB   = 28
)

// lineChart draws one line per run across the spec versions. Missing
// versions break the line. Every point has a hover title.
func lineChart(title string, xs []string, ss []series, f func(float64) string) template.HTML {
	const h = 220
	maxY := 0.0
	for _, s := range ss {
		for _, y := range s.Y {
			if !math.IsNaN(y) && y > maxY {
				maxY = y
			}
		}
	}
	top := niceMax(maxY)
	plotW, plotH := float64(chartW-padL-padR), float64(h-padT-padB)
	x := func(i int) float64 {
		if len(xs) == 1 {
			return padL + plotW/2
		}
		return padL + plotW*float64(i)/float64(len(xs)-1)
	}
	y := func(v float64) float64 { return padT + plotH*(1-v/top) }

	var b strings.Builder
	fmt.Fprintf(&b, `<figure class="chart"><figcaption>%s</figcaption><svg viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		template.HTMLEscapeString(title), chartW, h, template.HTMLEscapeString(title))
	gridAndYAxis(&b, top, y, f)
	for i, xv := range xs {
		fmt.Fprintf(&b, `<text class="tick" x="%.1f" y="%d" text-anchor="middle">%s</text>`, x(i), h-8, xv)
	}
	for _, s := range ss {
		var path strings.Builder
		pen := false
		for i, v := range s.Y {
			if math.IsNaN(v) {
				pen = false
				continue
			}
			cmd := "L"
			if !pen {
				cmd = "M"
			}
			fmt.Fprintf(&path, "%s%.1f %.1f ", cmd, x(i), y(v))
			pen = true
		}
		fmt.Fprintf(&b, `<path class="line" d="%s" style="stroke:var(--s%d)"/>`, path.String(), s.Slot)
		for i, v := range s.Y {
			if math.IsNaN(v) {
				continue
			}
			fmt.Fprintf(&b, `<g class="pt"><circle class="hit" cx="%.1f" cy="%.1f" r="10"/><circle cx="%.1f" cy="%.1f" r="4" style="fill:var(--s%d)"/><title>%s · %s: %s</title></g>`,
				x(i), y(v), x(i), y(v), s.Slot, template.HTMLEscapeString(s.Name), xs[i], f(v))
		}
	}
	b.WriteString(`</svg></figure>`)
	return template.HTML(b.String())
}

// barChart draws one horizontal bar per run.
func barChart(title string, bars []bar, f func(float64) string) template.HTML {
	const rowH, labelW, valueW = 26, 200, 70
	h := padT + rowH*len(bars) + 8
	maxV := 0.0
	for _, br := range bars {
		maxV = math.Max(maxV, br.Value)
	}
	top := niceMax(maxV)
	plotW := float64(chartW - labelW - valueW)
	var b strings.Builder
	fmt.Fprintf(&b, `<figure class="chart"><figcaption>%s</figcaption><svg viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		template.HTMLEscapeString(title), chartW, h, template.HTMLEscapeString(title))
	for i, br := range bars {
		yy := float64(padT + i*rowH)
		w := plotW * br.Value / top
		fmt.Fprintf(&b, `<text class="tick" x="%d" y="%.1f" text-anchor="end">%s</text>`, labelW-8, yy+15, template.HTMLEscapeString(cut(br.Label, 30)))
		if w > 0 {
			fmt.Fprintf(&b, `<g class="pt"><rect x="%d" y="%.1f" width="%.1f" height="16" rx="4" style="fill:var(--s%d)"/><title>%s: %s</title></g>`,
				labelW, yy+3, math.Max(w, 2), br.Slot, template.HTMLEscapeString(br.Label), f(br.Value))
		}
		fmt.Fprintf(&b, `<text class="val" x="%.1f" y="%.1f">%s</text>`, float64(labelW)+w+6, yy+15, f(br.Value))
	}
	b.WriteString(`</svg></figure>`)
	return template.HTML(b.String())
}

func gridAndYAxis(b *strings.Builder, top float64, y func(float64) float64, f func(float64) string) {
	for i := 0; i <= 4; i++ {
		v := top * float64(i) / 4
		fmt.Fprintf(b, `<line class="grid" x1="%d" x2="%d" y1="%.1f" y2="%.1f"/>`, padL, chartW-padR, y(v), y(v))
		fmt.Fprintf(b, `<text class="tick" x="%d" y="%.1f" text-anchor="end">%s</text>`, padL-8, y(v)+4, f(v))
	}
}

// niceMax rounds up to 1, 2 or 5 times a power of ten.
func niceMax(v float64) float64 {
	if v <= 0 {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 5, 10} {
		if v <= m*p {
			return m * p
		}
	}
	return 10 * p
}

// scenarios lists the benchmark scenarios in any run, in first-seen order.
func scenarios(runs []results.Run) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range runs {
		for _, v := range r.Versions {
			for _, b := range v.Bench {
				if !seen[b.Scenario] {
					seen[b.Scenario] = true
					out = append(out, b.Scenario)
				}
			}
		}
	}
	return out
}

func languages(runs []results.Run) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range runs {
		if !seen[r.Language] {
			seen[r.Language] = true
			out = append(out, r.Language)
		}
	}
	sort.Strings(out)
	return out
}

// slot gives a language its colour: fixed by its place among the languages
// in the report, so a language keeps its colour on every chart.
func slot(langs []string, l string) int {
	return sort.SearchStrings(langs, l)%8 + 1
}

func allVersions(runs []results.Run) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range runs {
		for _, v := range r.Versions {
			if !seen[v.Version] {
				seen[v.Version] = true
				out = append(out, v.Version)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return semverLess(out[i], out[j]) })
	return out
}

func semverLess(a, b string) bool {
	var x, y [3]int
	fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
	fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}

func label(r results.Run) string {
	parts := []string{r.Language, r.Harness}
	if r.Model != "" {
		parts = append(parts, r.Model)
	}
	return strings.Join(parts, " · ") + " (" + r.Started.Format("01-02 15:04") + ")"
}

func lastLines(r results.Run) int64 {
	for i := len(r.Versions) - 1; i >= 0; i-- {
		if r.Versions[i].WorkspaceLines > 0 {
			return r.Versions[i].WorkspaceLines
		}
	}
	return 0
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }
func countF(v float64) string      { return status.Count(int64(math.Round(v))) }
func durF(v float64) string        { return status.Duration(secs(v)) }
func bytesF(v float64) string      { return status.Bytes(int64(v)) }
func plainF(v float64) string      { return fmt.Sprintf("%.4g", v) }
func money(v float64) string       { return fmt.Sprintf("$%.2f", v) }

var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>psts results</title>
<style>
:root{color-scheme:light;--bg:#fff;--fg:#191919;--muted:#666;--grid:#e6e6e6;
--s1:#257de0;--s2:#f47230;--s3:#00b894;--s4:#f2a600;--s5:#ee7fac;--s6:#008a17;--s7:#6a4ce2;--s8:#ec4647}
@media (prefers-color-scheme:dark){:root:where(:not([data-theme="light"])){color-scheme:dark;--bg:#191919;--fg:#efefef;--muted:#9c9c9c;--grid:#333;
--s1:#338ced;--s2:#e76624;--s3:#00a888;--s4:#d28e05;--s5:#e24d8b;--s6:#0aac23;--s7:#9887ef;--s8:#eb6263}}
:root[data-theme="dark"]{color-scheme:dark;--bg:#191919;--fg:#efefef;--muted:#9c9c9c;--grid:#333;
--s1:#338ced;--s2:#e76624;--s3:#00a888;--s4:#d28e05;--s5:#e24d8b;--s6:#0aac23;--s7:#9887ef;--s8:#eb6263}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.45 system-ui,sans-serif}
main{max-width:1360px;margin:0 auto;padding:24px 16px}
h1{font-size:20px;margin:0 0 4px}h2{font-size:16px;margin:32px 0 8px}
.muted{color:var(--muted)}
.legend{display:flex;gap:16px;flex-wrap:wrap;margin:12px 0}
.legend span{display:inline-flex;align-items:center;gap:6px}
.sw{width:12px;height:12px;border-radius:3px;display:inline-block}
.grid2{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,560px),1fr));gap:16px}
.chart{margin:0}.chart figcaption{font-weight:600;margin-bottom:4px}
svg{width:100%;height:auto;overflow:visible}
.grid{stroke:var(--grid);stroke-width:1}
.tick,.val{fill:var(--muted);font-size:11px}.val{fill:var(--fg)}
.line{fill:none;stroke-width:2;stroke-linejoin:round}
.pt circle:not(.hit){stroke:var(--bg);stroke-width:2}.hit{fill:transparent}
.pt:hover circle:not(.hit){r:6}
.table{overflow-x:auto}table{border-collapse:collapse;width:100%}
th,td{text-align:left;padding:6px 10px;border-bottom:1px solid var(--grid);white-space:nowrap}
td.n,th.n{text-align:right;font-variant-numeric:tabular-nums}
</style></head><body><main>
<h1>Product story test suite: results</h1>
<p class="muted">{{len .Runs}} run(s), generated {{.Generated}}. Colour is the language. Hover a point for its run and value. The same numbers are in runs.csv, versions.csv and steps.csv next to this page.</p>
<div class="legend">{{range .Languages}}<span><i class="sw" style="background:var(--s{{.Slot}})"></i>{{.Name}}</span>{{end}}</div>
<h2>Runs</h2>
<div class="table"><table><thead><tr><th>Run</th><th class="n">Versions passed</th><th class="n">Tokens</th><th class="n">Harness cost</th><th class="n">Agent time</th><th class="n">Agent CPU</th><th class="n">Lines</th><th class="n">Service crashes</th><th>Stopped</th></tr></thead><tbody>
{{range .Runs}}<tr><td><i class="sw" style="background:var(--s{{.Slot}})"></i> {{.Label}}</td><td class="n">{{.Passed}}</td><td class="n">{{.Tokens}}</td><td class="n">{{.Cost}}</td><td class="n">{{.Agent}}</td><td class="n">{{.AgentCPU}}</td><td class="n">{{.Lines}}</td><td class="n">{{.Crashes}}</td><td>{{.Stopped}}</td></tr>
{{end}}</tbody></table></div>
<h2>Totals</h2><div class="grid2">{{range .Bars}}{{.}}{{end}}</div>
<h2>Across the story</h2><div class="grid2">{{range .Lines}}{{.}}{{end}}</div>
</main></body></html>
`))
