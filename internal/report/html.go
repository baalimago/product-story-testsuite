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
	return pageTmpl.Execute(w, buildPage(d))
}

// lineSpec is one chart across the spec versions, one line per run.
type lineSpec struct {
	title      string
	value      func(results.Version) float64
	fmt        func(float64) string
	cumulative bool
}

type series struct {
	Name  string
	Slot  int
	Class string
	Y     []float64
}

// perRunLines are the per-run charts of the "every run" section.
func perRunLines(d Data, versions []string) []template.HTML {
	langs := languages(d.Runs)
	specs := []lineSpec{
		{"Tokens so far, by spec version", func(v results.Version) float64 { return float64(v.TokensTotal) }, countF, true},
		{"Cost so far, by spec version", func(v results.Version) float64 { return v.HarnessCostUSD }, money, true},
		{"Lines in the workspace", func(v results.Version) float64 { return float64(v.WorkspaceLines) }, countF, false},
		{"Service peak memory during tests", func(v results.Version) float64 { return float64(v.ServicePeakMem) }, bytesF, false},
	}
	var out []template.HTML
	for _, l := range specs {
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
		out = append(out, lineChart(l.title, versions, ss, l.fmt))
	}
	return out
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
