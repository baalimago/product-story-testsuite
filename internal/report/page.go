package report

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
)

type pageData struct {
	Generated  string
	Runs       int
	Newest     string
	Groups     []groupView
	Columns    []string // summary table headers
	Strips     []template.HTML
	Bands      []template.HTML
	PerRun     []template.HTML
	Similarity template.HTML
	HideCSS    template.CSS
}

type groupView struct {
	Group
	Cells    []statCellView // summary table, one per column
	Sim      string         // mean similarity at the newest version
	RunRows  []runView
	Columns  []string
	SimTable template.HTML
}

type statCellView struct {
	Value, Spread, Title string
}

type runView struct {
	Label    string
	Cells    []string
	Versions []versionView
	Stopped  string
	Passed   string
}

type versionView struct {
	Version, Result, FirstTry, Tokens, Cost, Agent, Lines, Churn, Tests, Tools, Builds, TestRuns, HTTP, Bench string
	OK                                                                                                        bool
}

func buildPage(d Data) pageData {
	versions := allVersions(d.Runs)
	newest := ""
	if len(versions) > 0 {
		newest = versions[len(versions)-1]
	}
	scs := scenarios(d.Runs)
	groups := Groups(d)
	runsOf := func(g Group) []run {
		var rs []run
		for _, r := range g.Runs {
			rs = append(rs, run{Run: r, A: d.Analysis[r.Run]})
		}
		return rs
	}
	rms := runMetrics(scs, newest)
	page := pageData{Generated: time.Now().UTC().Format("2006-01-02 15:04 UTC"), Runs: len(d.Runs), Newest: newest}
	var short []runMetric
	for _, m := range rms {
		if m.Short != "" {
			short = append(short, m)
			page.Columns = append(page.Columns, m.Short)
		}
	}
	var hide strings.Builder
	for _, g := range groups {
		fmt.Fprintf(&hide, "body.hide-g%d .g%d{display:none}\n", g.Index, g.Index)
		rs := runsOf(g)
		gv := groupView{Group: g, Columns: page.Columns}
		for _, m := range short {
			gv.Cells = append(gv.Cells, statCell(values(rs, m.Value), m.Fmt))
		}
		sim, matrix := similarity(rs, newest)
		gv.Sim = "–"
		if !math.IsNaN(sim) {
			gv.Sim = pctF(100 * sim)
		}
		gv.SimTable = simTable(g, rs, matrix)
		for i, r := range rs {
			rv := runView{Label: runLabel(r.Run, i), Stopped: r.Stopped, Passed: fmt.Sprintf("%d/%d", r.VersionsPassed, len(r.Versions))}
			for _, m := range short {
				rv.Cells = append(rv.Cells, fmtNaN(m.Value(r), m.Fmt))
			}
			for _, v := range r.Versions {
				rv.Versions = append(rv.Versions, versionRowOf(r.version(v.Version)))
			}
			gv.RunRows = append(gv.RunRows, rv)
		}
		page.Groups = append(page.Groups, gv)
	}
	page.HideCSS = template.CSS(hide.String())

	for _, m := range rms {
		var rows []stripRow
		for _, g := range groups {
			row := stripRow{Group: g}
			for i, r := range runsOf(g) {
				row.Values = append(row.Values, m.Value(r))
				row.Labels = append(row.Labels, runLabel(r.Run, i))
			}
			rows = append(rows, row)
		}
		page.Strips = append(page.Strips, stripChart(m.Title, m.Note, rows, m.Fmt))
	}
	for _, m := range verMetrics(scs) {
		var ss []band
		for _, g := range groups {
			b := band{Group: g}
			rs := runsOf(g)
			for _, ver := range versions {
				var xs []float64
				for _, r := range rs {
					if v := r.version(ver); v.Has {
						xs = append(xs, m.Value(v))
					}
				}
				b.Stats = append(b.Stats, stat(xs))
			}
			ss = append(ss, b)
		}
		page.Bands = append(page.Bands, bandChart(m.Title, versions, ss, m.Fmt))
	}
	// How alike the runs of a language are, version by version.
	var sims []band
	for _, g := range groups {
		b := band{Group: g}
		rs := runsOf(g)
		for _, ver := range versions {
			var pairs []float64
			_, m := similarity(rs, ver)
			for i := range m {
				for j := i + 1; j < len(m); j++ {
					pairs = append(pairs, 100*m[i][j])
				}
			}
			b.Stats = append(b.Stats, stat(pairs))
		}
		sims = append(sims, b)
	}
	page.Similarity = bandChart("Similarity between runs of the same group (%)", versions, sims, pctF)
	page.PerRun = perRunLines(d, versions)
	return page
}

func values(rs []run, f func(run) float64) []float64 {
	out := make([]float64, len(rs))
	for i, r := range rs {
		out[i] = f(r)
	}
	return out
}

func statCell(xs []float64, f func(float64) string) statCellView {
	s := stat(xs)
	if s.N == 0 {
		return statCellView{Value: "–"}
	}
	c := statCellView{Value: f(s.Mean), Title: fmt.Sprintf("mean %s · median %s · min %s · max %s · %d run%s", f(s.Mean), f(s.Median), f(s.Min), f(s.Max), s.N, plural(s.N))}
	if s.N > 1 {
		c.Spread = "± " + f(s.SD)
	}
	return c
}

func fmtNaN(v float64, f func(float64) string) string {
	if math.IsNaN(v) {
		return "–"
	}
	return f(v)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// runLabel names a run within its group: its place, when it started, and
// its repeat number when it was one of a series.
func runLabel(r results.Run, i int) string {
	return fmt.Sprintf("#%d · %s", i+1, r.Started.Format("01-02 15:04"))
}

func versionRowOf(v version) versionView {
	vv := versionView{Version: v.Version.Version, OK: v.Passed}
	switch {
	case v.TooSlow:
		vv.Result = "too slow"
	case !v.Passed:
		vv.Result = "fails"
	case v.FixRounds == 0:
		vv.Result = "first try"
	default:
		vv.Result = fmt.Sprintf("after %d fix%s", v.FixRounds, map[bool]string{true: "", false: "es"}[v.FixRounds == 1])
	}
	vv.FirstTry = fmt.Sprintf("%d/%d", v.FirstTryPassed, v.TestsTotal)
	vv.Tokens = countF(float64(v.TokensTotal))
	vv.Cost = money(v.HarnessCostUSD)
	vv.Agent = durF(v.AgentSeconds)
	vv.Lines, vv.Churn, vv.Tests, vv.Tools, vv.Builds, vv.TestRuns, vv.HTTP = "–", "–", "–", "–", "–", "–", "–"
	if a := v.A; a.Version != "" {
		vv.Lines = countF(float64(a.CodeLines))
		vv.Churn = fmt.Sprintf("+%d −%d", a.Added, a.Removed)
		vv.Tests = fmt.Sprint(a.TestCases)
		vv.Tools = fmt.Sprint(a.ToolCalls)
		vv.Builds = fmt.Sprint(a.Builds)
		vv.TestRuns = fmt.Sprint(a.TestRuns)
		vv.HTTP = fmt.Sprint(a.HTTPProbes)
	}
	var bs []string
	for _, b := range v.Bench {
		s := b.Scenario + " " + msF(b.P99Ms)
		if t := b.Statuses["error"] + b.Dropped; t > 0 {
			s += fmt.Sprintf(" (%d timed out)", t)
		}
		bs = append(bs, s)
	}
	vv.Bench = strings.Join(bs, " · ")
	return vv
}

func msF(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1fms", v)
	}
	return fmt.Sprintf("%.0fms", v)
}

// ---- charts ---------------------------------------------------------------------

type stripRow struct {
	Group
	Values []float64
	Labels []string
}

// stripChart shows every run as a dot on one row per group, with the
// group's mean as a tick and its range as a line: the spread is visible,
// not hidden in an average.
func stripChart(title, note string, rows []stripRow, f func(float64) string) template.HTML {
	const rowH, labelW, valueW = 30, 170, 96
	h := padT + rowH*len(rows) + 22
	maxV := 0.0
	for _, r := range rows {
		for _, v := range r.Values {
			if !math.IsNaN(v) {
				maxV = math.Max(maxV, v)
			}
		}
	}
	top := niceMax(maxV)
	plotW := float64(chartW - labelW - valueW)
	x := func(v float64) float64 { return labelW + plotW*v/top }
	var b strings.Builder
	fmt.Fprintf(&b, `<figure class="chart"><figcaption>%s</figcaption><svg viewBox="0 0 %d %d" role="img" aria-label="%s">`,
		template.HTMLEscapeString(title), chartW, h, template.HTMLEscapeString(title))
	axisY := float64(padT + rowH*len(rows))
	for i := 0; i <= 4; i++ {
		v := top * float64(i) / 4
		fmt.Fprintf(&b, `<line class="grid" x1="%.1f" x2="%.1f" y1="%d" y2="%.1f"/>`, x(v), x(v), padT, axisY)
		fmt.Fprintf(&b, `<text class="tick" x="%.1f" y="%.1f" text-anchor="middle">%s</text>`, x(v), axisY+14, f(v))
	}
	for i, r := range rows {
		cy := float64(padT+i*rowH) + rowH/2
		s := stat(r.Values)
		fmt.Fprintf(&b, `<g class="g%d">`, r.Index)
		fmt.Fprintf(&b, `<text class="tick" x="%d" y="%.1f" text-anchor="end">%s</text>`, labelW-10, cy+4, template.HTMLEscapeString(cut(r.Name, 26)))
		if s.N == 0 {
			fmt.Fprintf(&b, `<text class="tick" x="%d" y="%.1f">no data</text></g>`, labelW+4, cy+4)
			continue
		}
		fmt.Fprintf(&b, `<line class="range" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" style="stroke:var(--s%d)"/>`, x(s.Min), x(s.Max), cy, cy, r.Slot)
		for j, v := range r.Values {
			if math.IsNaN(v) {
				continue
			}
			fmt.Fprintf(&b, `<g class="pt"><circle class="hit" cx="%.1f" cy="%.1f" r="10"/><circle class="dot" cx="%.1f" cy="%.1f" r="5" style="fill:var(--s%d)"/><title>%s %s: %s</title></g>`,
				x(v), cy, x(v), cy, r.Slot, template.HTMLEscapeString(r.Name), template.HTMLEscapeString(r.Labels[j]), f(v))
		}
		meanTitle := fmt.Sprintf("%s mean: %s over %d run%s", r.Name, f(s.Mean), s.N, plural(s.N))
		fmt.Fprintf(&b, `<g class="pt"><rect class="hit" x="%.1f" y="%.1f" width="12" height="24"/><line class="mean" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><title>%s</title></g>`,
			x(s.Mean)-6, cy-12, x(s.Mean), x(s.Mean), cy-10, cy+10, template.HTMLEscapeString(meanTitle))
		fmt.Fprintf(&b, `<text class="val" x="%d" y="%.1f">%s</text></g>`, chartW-valueW+10, cy+4, f(s.Mean))
	}
	b.WriteString(`</svg>`)
	if note != "" {
		fmt.Fprintf(&b, `<p class="note">%s Tick: mean; line: lowest to highest run.</p>`, template.HTMLEscapeString(note))
	}
	b.WriteString(`</figure>`)
	return template.HTML(b.String())
}

type band struct {
	Group
	Stats []Stat // one per version
}

// bandChart draws, per group, the mean across the spec versions and a
// shaded band from the lowest to the highest run.
func bandChart(title string, xs []string, bands []band, f func(float64) string) template.HTML {
	const h = 220
	maxY := 0.0
	for _, bd := range bands {
		for _, s := range bd.Stats {
			if s.N > 0 {
				maxY = math.Max(maxY, s.Max)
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
	for _, bd := range bands {
		fmt.Fprintf(&b, `<g class="g%d">`, bd.Index)
		// Runs of consecutive versions with data; gaps break the band.
		var segs [][]int
		var cur []int
		for i, s := range bd.Stats {
			if s.N == 0 {
				if len(cur) > 0 {
					segs = append(segs, cur)
				}
				cur = nil
				continue
			}
			cur = append(cur, i)
		}
		if len(cur) > 0 {
			segs = append(segs, cur)
		}
		for _, seg := range segs {
			var poly, line strings.Builder
			for _, i := range seg {
				fmt.Fprintf(&poly, "%.1f,%.1f ", x(i), y(bd.Stats[i].Max))
			}
			for k := len(seg) - 1; k >= 0; k-- {
				i := seg[k]
				fmt.Fprintf(&poly, "%.1f,%.1f ", x(i), y(bd.Stats[i].Min))
			}
			for k, i := range seg {
				cmd := "L"
				if k == 0 {
					cmd = "M"
				}
				fmt.Fprintf(&line, "%s%.1f %.1f ", cmd, x(i), y(bd.Stats[i].Mean))
			}
			fmt.Fprintf(&b, `<polygon class="band" points="%s" style="fill:var(--s%d)"/>`, poly.String(), bd.Slot)
			fmt.Fprintf(&b, `<path class="line" d="%s" style="stroke:var(--s%d)"/>`, line.String(), bd.Slot)
		}
		for i, s := range bd.Stats {
			if s.N == 0 {
				continue
			}
			t := fmt.Sprintf("%s · %s: mean %s", bd.Name, xs[i], f(s.Mean))
			if s.N > 1 {
				t += fmt.Sprintf(" (%s to %s, %d runs)", f(s.Min), f(s.Max), s.N)
			}
			fmt.Fprintf(&b, `<g class="pt"><circle class="hit" cx="%.1f" cy="%.1f" r="10"/><circle cx="%.1f" cy="%.1f" r="4" style="fill:var(--s%d)"/><title>%s</title></g>`,
				x(i), y(s.Mean), x(i), y(s.Mean), bd.Slot, template.HTMLEscapeString(t))
		}
		b.WriteString(`</g>`)
	}
	b.WriteString(`</svg></figure>`)
	return template.HTML(b.String())
}

// simTable is a group's pairwise similarity at the newest version, as a
// shaded matrix.
func simTable(g Group, rs []run, m [][]float64) template.HTML {
	if len(rs) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="table"><table class="sim"><thead><tr><th></th>`)
	for i := range rs {
		fmt.Fprintf(&b, `<th class="n">#%d</th>`, i+1)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i := range rs {
		fmt.Fprintf(&b, `<tr><th>%s</th>`, template.HTMLEscapeString(runLabel(rs[i].Run, i)))
		for j := range rs {
			v := m[i][j]
			if math.IsNaN(v) || i == j {
				b.WriteString(`<td class="n muted">–</td>`)
				continue
			}
			fmt.Fprintf(&b, `<td class="n" style="background:color-mix(in srgb, var(--s%d) %.0f%%, transparent)">%s</td>`, g.Slot, 70*v, pctF(100*v))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	return template.HTML(b.String())
}

var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>psts results</title>
<style>
:root{color-scheme:light;--bg:#fff;--fg:#191919;--muted:#666;--grid:#e6e6e6;--panel:#f6f6f6;
--s1:#257de0;--s2:#f47230;--s3:#00b894;--s4:#f2a600;--s5:#ee7fac;--s6:#008a17;--s7:#6a4ce2;--s8:#ec4647}
@media (prefers-color-scheme:dark){:root:where(:not([data-theme="light"])){color-scheme:dark;--bg:#191919;--fg:#efefef;--muted:#9c9c9c;--grid:#333;--panel:#222;
--s1:#338ced;--s2:#e76624;--s3:#00a888;--s4:#d28e05;--s5:#e24d8b;--s6:#0aac23;--s7:#9887ef;--s8:#eb6263}}
:root[data-theme="dark"]{color-scheme:dark;--bg:#191919;--fg:#efefef;--muted:#9c9c9c;--grid:#333;--panel:#222;
--s1:#338ced;--s2:#e76624;--s3:#00a888;--s4:#d28e05;--s5:#e24d8b;--s6:#0aac23;--s7:#9887ef;--s8:#eb6263}
body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.45 system-ui,sans-serif}
main{max-width:1360px;margin:0 auto;padding:24px 16px}
h1{font-size:20px;margin:0 0 4px}h2{font-size:17px;margin:36px 0 8px}h3{font-size:15px;margin:20px 0 6px}
.muted,.sd{color:var(--muted)}.sd{font-size:12px;margin-left:4px}
.toggles{display:flex;gap:8px 18px;flex-wrap:wrap;margin:14px 0;position:sticky;top:0;background:var(--bg);padding:8px 0;z-index:1;border-bottom:1px solid var(--grid)}
.toggles label{display:inline-flex;align-items:center;gap:6px;cursor:pointer}
.sw{width:12px;height:12px;border-radius:3px;display:inline-block;flex:none}
.grid2{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,560px),1fr));gap:20px}
.chart{margin:0}.chart figcaption{font-weight:600;margin-bottom:4px}.note{color:var(--muted);font-size:12px;margin:2px 0 0}
svg{width:100%;height:auto;overflow:visible}
.grid{stroke:var(--grid);stroke-width:1}
.tick,.val{fill:var(--muted);font-size:11px}.val{fill:var(--fg)}
.line{fill:none;stroke-width:2;stroke-linejoin:round}.band{opacity:.16;stroke:none}
.range{stroke-width:2;opacity:.45}.mean{stroke:var(--fg);stroke-width:2.5}
.pt circle:not(.hit){stroke:var(--bg);stroke-width:2}.hit{fill:transparent}
.pt:hover circle:not(.hit){r:7}
.table{overflow-x:auto}table{border-collapse:collapse;width:100%}
th,td{text-align:left;padding:6px 10px;border-bottom:1px solid var(--grid);white-space:nowrap}
td.n,th.n{text-align:right;font-variant-numeric:tabular-nums}
td.bad{color:var(--s8)}
details{margin:6px 0;border:1px solid var(--grid);border-radius:6px;padding:4px 10px}
details>summary{cursor:pointer;padding:4px 0}
table.sim{width:auto}
{{.HideCSS}}
</style></head><body><main>
<h1>Product story test suite: results</h1>
<p class="muted">{{.Runs}} run(s) in {{len .Groups}} group(s), generated {{.Generated}}. A group is one language with one harness and model; its numbers are means over its runs, with the spread next to them. Colour is the language. Hover any point for its run and value. Every number is also in the CSV files next to this page.</p>
<div class="toggles">{{range .Groups}}<label><input type="checkbox" checked data-g="{{.Index}}"><i class="sw" style="background:var(--s{{.Slot}})"></i>{{.Name}} <span class="muted">({{len .Runs}})</span></label>{{end}}</div>

<h2>Groups</h2>
<div class="table"><table><thead><tr><th>Group</th><th class="n">Runs</th>{{range .Columns}}<th class="n">{{.}}</th>{{end}}<th class="n">Similarity</th></tr></thead><tbody>
{{range .Groups}}<tr class="g{{.Index}}"><td><i class="sw" style="background:var(--s{{.Slot}})"></i> {{.Name}}</td><td class="n">{{len .Runs}}</td>{{range .Cells}}<td class="n" title="{{.Title}}">{{.Value}}{{if .Spread}}<span class="sd">{{.Spread}}</span>{{end}}</td>{{end}}<td class="n">{{.Sim}}</td></tr>
{{end}}</tbody></table></div>
<p class="note">Means, ± the standard deviation over the group's runs; hover a cell for median and range. Code numbers come from the workspace at the last version; similarity is how much the group's runs share their code at {{.Newest}}.</p>

<h2>Spread across runs</h2><div class="grid2">{{range .Strips}}{{.}}{{end}}</div>

<h2>Across the story</h2>
<p class="note">Line: the group's mean at each spec version; band: its lowest to highest run.</p>
<div class="grid2">{{range .Bands}}{{.}}{{end}}{{.Similarity}}</div>

<h2>Run by run</h2>
{{range .Groups}}<section class="g{{.Index}}"><h3><i class="sw" style="background:var(--s{{.Slot}})"></i> {{.Name}}</h3>
<div class="table"><table><thead><tr><th>Run</th><th class="n">Passed</th>{{range .Columns}}<th class="n">{{.}}</th>{{end}}<th>Stopped</th></tr></thead><tbody>
{{range .RunRows}}<tr><td>{{.Label}}</td><td class="n">{{.Passed}}</td>{{range .Cells}}<td class="n">{{.}}</td>{{end}}<td>{{.Stopped}}</td></tr>
{{end}}</tbody></table></div>
{{if .SimTable}}<p class="note">Code similarity between these runs at the last version:</p>{{.SimTable}}{{end}}
{{range .RunRows}}<details><summary>{{.Label}}: version by version</summary>
<div class="table"><table><thead><tr><th>Version</th><th>Result</th><th class="n">First try</th><th class="n">Tokens</th><th class="n">Cost</th><th class="n">Agent time</th><th class="n">Code lines</th><th class="n">Changed</th><th class="n">Tests written</th><th class="n">Tool calls</th><th class="n">Builds</th><th class="n">Test runs</th><th class="n">curl</th><th>Benchmark p99</th></tr></thead><tbody>
{{range .Versions}}<tr><td>{{.Version}}</td><td{{if not .OK}} class="bad"{{end}}>{{.Result}}</td><td class="n">{{.FirstTry}}</td><td class="n">{{.Tokens}}</td><td class="n">{{.Cost}}</td><td class="n">{{.Agent}}</td><td class="n">{{.Lines}}</td><td class="n">{{.Churn}}</td><td class="n">{{.Tests}}</td><td class="n">{{.Tools}}</td><td class="n">{{.Builds}}</td><td class="n">{{.TestRuns}}</td><td class="n">{{.HTTP}}</td><td>{{.Bench}}</td></tr>
{{end}}</tbody></table></div></details>
{{end}}</section>
{{end}}

<h2>Every run, line by line</h2>
<details><summary>One line per run, coloured by language</summary><div class="grid2">{{range .PerRun}}{{.}}{{end}}</div></details>
</main>
<script>
document.querySelectorAll('.toggles input').forEach(function(cb){
  cb.addEventListener('change', function(){ document.body.classList.toggle('hide-g'+cb.dataset.g, !cb.checked); });
});
</script>
</body></html>
`))
