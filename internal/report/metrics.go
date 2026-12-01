package report

import (
	"math"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
)

// runMetric is one number per run, compared across the groups.
type runMetric struct {
	Title string
	Short string // column header in the summary table; "" keeps it out
	Value func(run) float64
	Fmt   func(float64) string
	Note  string // what it means, shown under the chart
}

// verMetric is one number per run and spec version.
type verMetric struct {
	Title string
	Value func(version) float64
	Fmt   func(float64) string
}

func nan() float64 { return math.NaN() }

// code reads an analysis number, NaN when the run has no workspace.
func code(v version, f func(analysis.Version) float64) float64 {
	if !v.Has || v.A.Version == "" {
		return nan()
	}
	return f(v.A)
}

func pct(a, b float64) float64 {
	if b == 0 {
		return nan()
	}
	return 100 * a / b
}

// runMetrics are the per-run numbers, in the order the page shows them.
func runMetrics(scenarios []string, newest string) []runMetric {
	ms := []runMetric{
		{"Cost reported by the harness", "Cost", func(r run) float64 { return r.HarnessCostUSD }, money, "Whole run, every version and fix round."},
		{"Tokens", "Tokens", func(r run) float64 { return float64(r.TokensTotal) }, countF, "Input, output and cache tokens through the meter."},
		{"Agent time", "Agent time", func(r run) float64 { return r.AgentSeconds }, durF, "Wall time the agent worked, summed over turns."},
		{"Versions passed", "Passed", func(r run) float64 { return float64(r.VersionsPassed) }, plainF, "Tests and the speed gate, after fix rounds."},
		{"Fix rounds", "Fix rounds", func(r run) float64 {
			n := 0
			for _, v := range r.Versions {
				n += v.FixRounds
			}
			return float64(n)
		}, plainF, "Rounds after the first try, summed over versions."},
		{"Tests passed on the first try", "First try", func(r run) float64 {
			a, b := 0, 0
			for _, v := range r.Versions {
				a += v.FirstTryPassed
				b += v.TestsTotal
			}
			return pct(float64(a), float64(b))
		}, pctF, "Share of all tests, over all versions, that passed before any feedback."},
		{"Lines of code at the end", "Code lines", func(r run) float64 {
			return code(r.last(), func(a analysis.Version) float64 { return float64(a.CodeLines) })
		}, countF, "Source lines that aren't blank or only a comment, at the last version."},
		{"Lines changed over the story", "Churn", func(r run) float64 {
			return r.sumA(func(a analysis.Version) float64 { return float64(a.Added + a.Removed) })
		}, countF, "Lines added plus removed, summed over the versions."},
		{"Test cases the agent wrote", "Tests written", func(r run) float64 {
			return code(r.last(), func(a analysis.Version) float64 { return float64(a.TestCases) })
		}, plainF, "At the last version."},
		{"Share of code that is tests", "", func(r run) float64 {
			return code(r.last(), func(a analysis.Version) float64 { return pct(float64(a.TestLines), float64(a.CodeLines)) })
		}, pctF, "Test code lines over all code lines, at the last version."},
		{"Dependencies", "Deps", func(r run) float64 {
			return code(r.last(), func(a analysis.Version) float64 { return float64(a.Dependencies) })
		}, plainF, "Direct dependencies in the build files, at the last version."},
		{"Tool calls", "", func(r run) float64 {
			return r.sumA(func(a analysis.Version) float64 { return float64(a.ToolCalls) })
		}, countF, "Every tool the agent used, over the whole run."},
		{"Test suite runs", "Test runs", func(r run) float64 {
			return r.sumA(func(a analysis.Version) float64 { return float64(a.TestRuns) })
		}, plainF, "Shell commands that ran a test suite (go test, cargo test, mvn test, npm test...)."},
		{"Manual HTTP checks", "curl", func(r run) float64 {
			return r.sumA(func(a analysis.Version) float64 { return float64(a.HTTPProbes) })
		}, plainF, "Shell commands that called the service by hand (curl, wget)."},
		{"Builds", "", func(r run) float64 {
			return r.sumA(func(a analysis.Version) float64 { return float64(a.Builds) })
		}, plainF, "Shell commands that compiled, type checked or installed dependencies."},
		{"Service crashes", "Crashes", func(r run) float64 { return float64(r.ServiceCrashes) }, plainF, "Test and benchmark phases in which the service died."},
	}
	for _, sc := range scenarios {
		sc := sc
		at := func(r run) (version, bool) {
			v := r.version(newest)
			if !v.Has {
				return v, false
			}
			_, ok := benchOf(v, sc)
			return v, ok
		}
		ms = append(ms,
			runMetric{"Benchmark " + sc + " at " + newest + ": p99 latency", "", func(r run) float64 {
				if v, ok := at(r); ok {
					b, _ := benchOf(v, sc)
					return b.P99Ms
				}
				return nan()
			}, msFmt, "Slowest 1% of requests, counted from when each was due."},
			runMetric{"Benchmark " + sc + " at " + newest + ": service CPU per request", "", func(r run) float64 {
				if v, ok := at(r); ok {
					if b, _ := benchOf(v, sc); b.Requests > 0 && b.CPUSeconds > 0 {
						return 1000 * b.CPUSeconds / float64(b.Requests)
					}
				}
				return nan()
			}, msFmt, "CPU time the service spent per request."},
		)
	}
	ms = append(ms, runMetric{"Service memory under load at " + newest, "", func(r run) float64 {
		v := r.version(newest)
		m := nan()
		for _, b := range v.Bench {
			if b.MemBytes > 0 && (math.IsNaN(m) || float64(b.MemBytes) > m) {
				m = float64(b.MemBytes)
			}
		}
		return m
	}, bytesF, "The most the service held in memory at the end of a scenario."})
	return ms
}

// verMetrics are the per-version numbers for the charts across the story.
func verMetrics(scenarios []string) []verMetric {
	ms := []verMetric{
		{"Cost per version", func(v version) float64 { return v.HarnessCostUSD }, money},
		{"Tokens per version", func(v version) float64 { return float64(v.TokensTotal) }, countF},
		{"Agent time per version", func(v version) float64 { return v.AgentSeconds }, durF},
		{"Fix rounds", func(v version) float64 { return float64(v.FixRounds) }, plainF},
		{"Tests passed on the first try", func(v version) float64 {
			return pct(float64(v.FirstTryPassed), float64(v.TestsTotal))
		}, pctF},
		{"Lines of code", func(v version) float64 {
			return code(v, func(a analysis.Version) float64 { return float64(a.CodeLines) })
		}, countF},
		{"Lines changed (added + removed)", func(v version) float64 {
			return code(v, func(a analysis.Version) float64 { return float64(a.Added + a.Removed) })
		}, countF},
		{"Test cases the agent wrote", func(v version) float64 {
			return code(v, func(a analysis.Version) float64 { return float64(a.TestCases) })
		}, plainF},
		{"Tool calls", func(v version) float64 {
			return code(v, func(a analysis.Version) float64 { return float64(a.ToolCalls) })
		}, plainF},
		{"Manual HTTP checks (curl)", func(v version) float64 {
			return code(v, func(a analysis.Version) float64 { return float64(a.HTTPProbes) })
		}, plainF},
		{"Build time", func(v version) float64 { return v.BuildSeconds }, durF},
	}
	for _, sc := range scenarios {
		sc := sc
		ms = append(ms, verMetric{"Benchmark " + sc + ": p99 latency", func(v version) float64 {
			if b, ok := benchOf(v, sc); ok {
				return b.P99Ms
			}
			return nan()
		}, msFmt})
	}
	return ms
}

func pctF(v float64) string  { return plainF(math.Round(v*10)/10) + "%" }
func msFmt(v float64) string { return plainF(v) + " ms" }
