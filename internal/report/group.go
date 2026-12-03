package report

import (
	"math"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Group is the runs of one language with one harness, model and session
// length: the unit that is compared. One run says little; a group's mean
// and spread say more the more runs it has.
type Group struct {
	Name     string // "go · claude-code", plus the model and session when set
	Language string
	Slot     int // colour, by language
	Index    int // place among the groups, for show/hide
	Runs     []results.Run
}

func groupKey(r results.Run) string {
	parts := []string{r.Language, r.Harness}
	if r.Model != "" {
		parts = append(parts, r.Model)
	}
	// Runs with different session lengths are different experiments.
	if r.Session != "" {
		parts = append(parts, "session per "+r.Session)
	}
	// So are runs whose sessions start with and without the harness's state.
	if r.State != "" {
		parts = append(parts, r.State+" harness state")
	}
	return strings.Join(parts, " · ")
}

// Groups splits the runs by language, harness, model and session.
func Groups(d Data) []Group {
	langs := languages(d.Runs)
	by := map[string]*Group{}
	var keys []string
	for _, r := range d.Runs {
		k := groupKey(r)
		g, ok := by[k]
		if !ok {
			g = &Group{Name: k, Language: r.Language, Slot: slot(langs, r.Language)}
			by[k] = g
			keys = append(keys, k)
		}
		g.Runs = append(g.Runs, r)
	}
	sort.Strings(keys)
	out := make([]Group, len(keys))
	for i, k := range keys {
		out[i] = *by[k]
		out[i].Index = i
	}
	return out
}

// Stat summarises one metric over a group's runs. NaN values (a run that
// lacks the metric) are left out of N.
type Stat struct {
	N                          int
	Mean, Median, SD, Min, Max float64
}

func stat(xs []float64) Stat {
	var v []float64
	for _, x := range xs {
		if !math.IsNaN(x) {
			v = append(v, x)
		}
	}
	s := Stat{N: len(v), Mean: math.NaN(), Median: math.NaN(), SD: math.NaN(), Min: math.NaN(), Max: math.NaN()}
	if len(v) == 0 {
		return s
	}
	sort.Float64s(v)
	s.Min, s.Max = v[0], v[len(v)-1]
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	s.Mean = sum / float64(len(v))
	if n := len(v); n%2 == 1 {
		s.Median = v[n/2]
	} else {
		s.Median = (v[n/2-1] + v[n/2]) / 2
	}
	if len(v) > 1 {
		ss := 0.0
		for _, x := range v {
			ss += (x - s.Mean) * (x - s.Mean)
		}
		s.SD = math.Sqrt(ss / float64(len(v)-1))
	}
	return s
}

// run is one run with its analysis, the input to every metric.
type run struct {
	results.Run
	A analysis.Run
}

// version is one spec version of a run with its analysis; Has says whether
// the run reached it.
type version struct {
	results.Version
	A   analysis.Version
	Has bool
}

func (r run) version(v string) version {
	for _, rv := range r.Versions {
		if rv.Version == v {
			av, _ := r.A.Find(v)
			return version{Version: rv, A: av, Has: true}
		}
	}
	return version{}
}

// last is the run's newest version.
func (r run) last() version {
	if len(r.Versions) == 0 {
		return version{}
	}
	return r.version(r.Versions[len(r.Versions)-1].Version)
}

func (r run) sumA(f func(analysis.Version) float64) float64 {
	if len(r.A.Versions) == 0 {
		return math.NaN()
	}
	s := 0.0
	for _, v := range r.A.Versions {
		s += f(v)
	}
	return s
}

func benchOf(v version, scenario string) (results.Bench, bool) {
	for _, b := range v.Bench {
		if b.Scenario == scenario {
			return b, true
		}
	}
	return results.Bench{}, false
}

// similarity is the mean pairwise similarity of the runs' code at version
// v, NaN with fewer than two runs that reached it.
func similarity(rs []run, v string) (float64, [][]float64) {
	m := make([][]float64, len(rs))
	sum, n := 0.0, 0
	for i := range rs {
		m[i] = make([]float64, len(rs))
		a, okA := rs[i].A.Find(v)
		for j := range rs {
			m[i][j] = math.NaN()
			b, okB := rs[j].A.Find(v)
			if !okA || !okB {
				continue
			}
			m[i][j] = analysis.Similarity(a, b)
			if i < j {
				sum += m[i][j]
				n++
			}
		}
	}
	if n == 0 {
		return math.NaN(), m
	}
	return sum / float64(n), m
}

// countV counts the run's versions that f holds for.
func (r run) countV(f func(version) bool) int {
	n := 0
	for _, rv := range r.Versions {
		if f(version{Version: rv, Has: true}) {
			n++
		}
	}
	return n
}
