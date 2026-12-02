// Package site builds the public website of the benchmark: what the
// product story is, how a run is graded, and what the runs found, language
// by language. It is a handful of static pages with their data inlined, so
// the output directory can be opened from disk or served by anything.
package site

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/report"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Repo is where the site links to for specs, docs and code.
const Repo = "https://github.com/baalimago/product-story-testsuite"

// Site is everything the pages show.
type Site struct {
	Generated time.Time
	Repo      string
	Releases  []Release
	Langs     []Lang
	Runs      []Run
	Setup     Setup
	Findings  Findings
	// Versions is every version a run took on, oldest first.
	Versions []string
}

// Release is one spec version of the story.
type Release struct {
	Version string
	Kind    string // "major", "minor" or "patch"
	Intro   string // the changelog's opening words, as the product team said it
	Tests   int    // hidden tests at this version, as the runs saw them
	// NewScenarios are the benchmark scenarios that start here.
	NewScenarios []string
	// How the runs did here.
	FirstTry, Fixed, Slow, Failed int
}

// Runs is the number of runs that took on the release.
func (r Release) Runs() int { return r.FirstTry + r.Fixed + r.Slow + r.Failed }

// Setup is how the runs were set up, from the newest run: the fixed
// conditions every language had.
type Setup struct {
	Harnesses     []string
	Prompts       string
	Session       string
	Rounds        int
	ServiceCPUs   string
	ServiceMemory string
	AgentCPUs     string
	AgentMemory   string
	BenchRate     int
	BenchSeconds  float64
	BenchAnimals  int
	TimeoutMs     float64
	MaxTimeoutPct float64
	Database      string
}

// Stat is a metric over a language's complete runs.
type Stat struct {
	Mean, Min, Max float64
	N              int
}

func statOf(xs []float64) Stat {
	s := Stat{Min: math.Inf(1), Max: math.Inf(-1)}
	for _, x := range xs {
		if math.IsNaN(x) {
			continue
		}
		s.N++
		s.Mean += x
		s.Min = math.Min(s.Min, x)
		s.Max = math.Max(s.Max, x)
	}
	if s.N == 0 {
		return Stat{Mean: math.NaN(), Min: math.NaN(), Max: math.NaN()}
	}
	s.Mean /= float64(s.N)
	return s
}

// Spread says whether the runs disagree enough to show a range.
func (s Stat) Spread() bool { return s.N > 1 && s.Max > s.Min }

// Lang is one language's runs, summarised. Only complete runs count
// towards the numbers; interrupted ones are shown but left out.
type Lang struct {
	Key, Name string
	Slot      int
	Runs      int // all runs
	Complete  int // runs that went to the end of the story
	Cost      Stat
	Tokens    Stat
	Hours     Stat // agent time
	Passed    Stat // versions passed
	Streak    Stat // versions passed before the first failure
	FixRounds Stat
	PeakMem   Stat // the service's peak memory over the story
	CostPer   Stat // dollars per version passed
}

// Run is one run of the story.
type Run struct {
	Name, Language, LangName, Harness, Model, Session string
	Slot                                              int
	Started                                           time.Time
	Stopped                                           string // why it ended early, if it did
	Cost                                              float64
	Tokens                                            int64
	AgentSeconds                                      float64
	Passed, Attempted, Streak, FixRounds              int
	PeakMem                                           int64
	CodeLines                                         int // at the last version, from the workspace; 0 without one
	Cells                                             []Cell
}

// Complete is true for a run that went through every version it set out to.
func (r Run) Complete() bool { return r.Stopped == "" }

// TokensF is Tokens for the formatting helpers.
func (r Run) TokensF() float64 { return float64(r.Tokens) }

// Hours is the agent's time in hours.
func (r Run) Hours() float64 { return r.AgentSeconds / 3600 }

// Label is the run's short name on the page.
func (r Run) Label() string {
	return r.LangName + " · " + r.Started.UTC().Format("Jan 2 15:04")
}

// Cell is one version of one run.
type Cell struct {
	Version string
	// Status is "first" (passed on the first try), "fixed" (passed after
	// fix rounds), "slow" (tests pass, failed the speed gate), "failed"
	// (tests still failing after the last round) or "none" (not reached).
	Status       string
	Why          string
	FixRounds    int
	Cost         float64
	CumCost      float64
	Tokens       int64
	AgentSeconds float64
	PeakMem      int64
	P99Mixed     float64 // NaN when the mixed scenario didn't run
	TestsPassed  int
	TestsTotal   int
}

// Findings are the sentences the overview leads with, worked out from the
// data so the page never says more than the runs do.
type Findings struct {
	Title      string
	Lead       string
	Cheapest   *Lang
	Furthest   *Lang
	AllPassed  int // runs that passed every version
	Complete   int
	FirstBreak string // the version where most runs first failed
	// The release that cost the most, on average over complete runs, and
	// its share of all their spend.
	Costliest      string
	CostliestMean  float64
	CostliestShare float64
	CostTitle      string
	HasCode        bool // some run had its workspace analysed
	Majors         int  // major releases, the first included
	MaxTests       int  // hidden tests at the largest release
}

// langOrder fixes each language's colour, so a language looks the same in
// every chart and on every site build, whatever else was run.
var langOrder = []string{"typescript", "rust", "go", "java"}

func slotOf(lang string, others []string) int {
	for i, l := range langOrder {
		if l == lang {
			return i
		}
	}
	for i, l := range others {
		if l == lang {
			return len(langOrder) + i
		}
	}
	return len(langOrder)
}

// Build works out the site from loaded runs and the story's releases.
func Build(d report.Data, releases []Release, now time.Time) Site {
	s := Site{Generated: now.UTC(), Repo: Repo, Releases: releases}
	var others []string
	seen := map[string]bool{}
	for _, r := range d.Runs {
		if !seen[r.Language] {
			seen[r.Language] = true
			if slotOf(r.Language, nil) == len(langOrder) {
				others = append(others, r.Language)
			}
		}
	}
	sort.Strings(others)

	versionSet := map[string]bool{}
	for _, rel := range releases {
		versionSet[rel.Version] = true
	}
	for _, r := range d.Runs {
		for _, v := range r.Versions {
			versionSet[v.Version] = true
		}
	}
	for v := range versionSet {
		s.Versions = append(s.Versions, v)
	}
	sort.Slice(s.Versions, func(i, j int) bool { return semverLess(s.Versions[i], s.Versions[j]) })

	steps := map[string][]results.Step{}
	for _, st := range d.Steps {
		steps[st.Run] = append(steps[st.Run], st)
	}
	for _, r := range d.Runs {
		s.Runs = append(s.Runs, buildRun(r, steps[r.Run], s.Versions, slotOf(r.Language, others), d))
	}
	sort.SliceStable(s.Runs, func(i, j int) bool {
		a, b := s.Runs[i], s.Runs[j]
		if a.Slot != b.Slot {
			return a.Slot < b.Slot
		}
		return a.Started.Before(b.Started)
	})
	s.Langs = buildLangs(s.Runs)
	s.Releases = fillReleases(releases, s.Runs, s.Versions)
	s.Setup = buildSetup(d.Runs)
	s.Findings = findings(s)
	return s
}

func buildRun(r results.Run, steps []results.Step, versions []string, slot int, d report.Data) Run {
	out := Run{
		Name: r.Run, Language: r.Language, LangName: langName(r), Harness: r.Harness, Model: r.Model,
		Session: r.Session, Slot: slot, Started: r.Started, Stopped: r.Stopped,
		Cost: r.HarnessCostUSD, Tokens: r.TokensTotal, AgentSeconds: r.AgentSeconds,
	}
	if a, ok := d.Analysis[r.Run].Last(); ok {
		out.CodeLines = a.CodeLines
	}
	by := map[string]results.Version{}
	for _, v := range r.Versions {
		by[v.Version] = v
	}
	broken := false
	var cum float64
	for _, ver := range versions {
		v, ok := by[ver]
		if !ok {
			out.Cells = append(out.Cells, Cell{Version: ver, Status: "none", P99Mixed: math.NaN()})
			continue
		}
		out.Attempted++
		cum += v.HarnessCostUSD
		c := Cell{
			Version: ver, FixRounds: v.FixRounds, Cost: v.HarnessCostUSD, CumCost: cum, Tokens: v.TokensTotal,
			AgentSeconds: v.AgentSeconds, PeakMem: v.ServicePeakMem, P99Mixed: math.NaN(),
			TestsPassed: v.FinalPassed, TestsTotal: v.TestsTotal,
		}
		for _, b := range v.Bench {
			if b.Scenario == "mixed" {
				c.P99Mixed = b.P99Ms
			}
		}
		switch {
		case v.Passed && v.FixRounds == 0:
			c.Status = "first"
		case v.Passed:
			c.Status = "fixed"
		case v.TooSlow:
			c.Status = "slow"
			c.Why = slowWhy(steps, ver)
		default:
			c.Status = "failed"
			c.Why = failedWhy(v, steps)
		}
		if v.Passed {
			out.Passed++
			if !broken {
				out.Streak++
			}
		} else {
			broken = true
		}
		out.FixRounds += v.FixRounds
		out.PeakMem = max(out.PeakMem, v.ServicePeakMem)
		out.Cells = append(out.Cells, c)
	}
	return out
}

func langName(r results.Run) string {
	if r.LanguageName != "" {
		return strings.Fields(r.LanguageName)[0]
	}
	return r.Language
}

// slowWhy is the speed gate's reason from the last benchmark that failed
// it, cut to what a reader needs.
func slowWhy(steps []results.Step, version string) string {
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if st.Version != version || st.Phase != results.PhaseBench || st.OK {
			continue
		}
		d := strings.TrimPrefix(st.Detail, "too slow: ")
		if strings.HasPrefix(d, "seeding: ") {
			d = strings.TrimPrefix(d, "seeding: ")
			if f := strings.Fields(d); len(f) >= 2 {
				return "seeding timed out at " + f[0] + " " + strings.TrimSuffix(f[1], ":")
			}
			return "seeding timed out"
		}
		return cutAt(d, 120)
	}
	return "too slow under load"
}

func failedWhy(v results.Version, steps []results.Step) string {
	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if st.Version != v.Version {
			continue
		}
		if (st.Phase == results.PhaseBuild || st.Phase == results.PhaseStart) && !st.OK {
			return st.Phase + " failed"
		}
		if st.Phase == results.PhaseTest {
			if st.ServiceCrashed {
				return "service crashed during the tests"
			}
			break
		}
	}
	return plural(v.TestsTotal-v.FinalPassed, "test") + " still failing"
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return itoa(n) + " " + what + "s"
}

func cutAt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

func buildLangs(runs []Run) []Lang {
	by := map[string]*Lang{}
	var order []string
	for _, r := range runs {
		l, ok := by[r.Language]
		if !ok {
			l = &Lang{Key: r.Language, Name: r.LangName, Slot: r.Slot}
			by[r.Language] = l
			order = append(order, r.Language)
		}
		l.Runs++
	}
	var out []Lang
	for _, k := range order {
		l := by[k]
		var cost, tok, hrs, passed, streak, fixes, mem, per []float64
		for _, r := range runs {
			if r.Language != k || !r.Complete() {
				continue
			}
			l.Complete++
			cost = append(cost, r.Cost)
			tok = append(tok, float64(r.Tokens))
			hrs = append(hrs, r.AgentSeconds/3600)
			passed = append(passed, float64(r.Passed))
			streak = append(streak, float64(r.Streak))
			fixes = append(fixes, float64(r.FixRounds))
			mem = append(mem, float64(r.PeakMem))
			if r.Passed > 0 {
				per = append(per, r.Cost/float64(r.Passed))
			}
		}
		l.Cost, l.Tokens, l.Hours, l.Passed = statOf(cost), statOf(tok), statOf(hrs), statOf(passed)
		l.Streak, l.FixRounds, l.PeakMem, l.CostPer = statOf(streak), statOf(fixes), statOf(mem), statOf(per)
		out = append(out, *l)
	}
	return out
}

func fillReleases(rels []Release, runs []Run, versions []string) []Release {
	by := map[string]int{}
	for i, r := range rels {
		by[r.Version] = i
	}
	// A version with runs but no spec folder (the site built without
	// specs) still gets a row.
	for _, v := range versions {
		if _, ok := by[v]; !ok {
			by[v] = len(rels)
			rels = append(rels, Release{Version: v, Kind: kindOf(v, "")})
		}
	}
	for _, r := range runs {
		for _, c := range r.Cells {
			rel := &rels[by[c.Version]]
			switch c.Status {
			case "first":
				rel.FirstTry++
			case "fixed":
				rel.Fixed++
			case "slow":
				rel.Slow++
			case "failed":
				rel.Failed++
			}
			if c.Status != "none" {
				rel.Tests = max(rel.Tests, c.TestsTotal)
			}
		}
	}
	sort.Slice(rels, func(i, j int) bool { return semverLess(rels[i].Version, rels[j].Version) })
	return rels
}

func buildSetup(runs []results.Run) Setup {
	var s Setup
	if len(runs) == 0 {
		return s
	}
	newest := runs[0]
	hs := map[string]bool{}
	for _, r := range runs {
		if r.Started.After(newest.Started) {
			newest = r
		}
		if !hs[r.Harness] {
			hs[r.Harness] = true
			s.Harnesses = append(s.Harnesses, r.Harness)
		}
	}
	sort.Strings(s.Harnesses)
	r := newest
	s.Prompts, s.Session, s.Rounds = r.Prompts, r.Session, r.Rounds
	s.ServiceCPUs, s.ServiceMemory, s.AgentCPUs, s.AgentMemory = r.ServiceCPUs, r.ServiceMemory, r.AgentCPUs, r.AgentMemory
	s.BenchRate, s.BenchSeconds, s.BenchAnimals = r.BenchRate, r.BenchSeconds, r.BenchAnimals
	s.TimeoutMs, s.MaxTimeoutPct = r.BenchTimeoutSeconds*1000, r.BenchMaxTimeoutPct
	if r.Database != "" {
		s.Database = strings.SplitN(r.Database, "@", 2)[0]
	}
	if s.Session == "" {
		s.Session = "run"
	}
	return s
}

func findings(s Site) Findings {
	f := Findings{}
	for _, r := range s.Runs {
		if !r.Complete() {
			continue
		}
		f.Complete++
		if r.Passed == len(s.Versions) {
			f.AllPassed++
		}
	}
	for i := range s.Langs {
		l := &s.Langs[i]
		if l.Complete == 0 {
			continue
		}
		if f.Cheapest == nil || l.Cost.Mean < f.Cheapest.Cost.Mean {
			f.Cheapest = l
		}
		if f.Furthest == nil || l.Passed.Mean > f.Furthest.Passed.Mean {
			f.Furthest = l
		}
	}
	// Where the most runs first stopped passing.
	firstFail := map[string]int{}
	for _, r := range s.Runs {
		for _, c := range r.Cells {
			if c.Status == "slow" || c.Status == "failed" {
				firstFail[c.Version]++
				break
			}
		}
	}
	best := 0
	for _, v := range s.Versions {
		if firstFail[v] > best {
			best, f.FirstBreak = firstFail[v], v
		}
	}
	for _, r := range s.Runs {
		if r.CodeLines > 0 {
			f.HasCode = true
		}
	}
	for _, r := range s.Releases {
		if r.Kind == "major" {
			f.Majors++
		}
		f.MaxTests = max(f.MaxTests, r.Tests)
	}
	var total float64
	per := map[string]float64{}
	for _, r := range s.Runs {
		if !r.Complete() {
			continue
		}
		for _, c := range r.Cells {
			per[c.Version] += c.Cost
			total += c.Cost
		}
	}
	for _, v := range s.Versions {
		if per[v] > per[f.Costliest] || f.Costliest == "" {
			f.Costliest = v
		}
	}
	if total > 0 && f.Complete > 0 {
		f.CostliestMean = per[f.Costliest] / float64(f.Complete)
		f.CostliestShare = per[f.Costliest] / total
		f.CostTitle = f.Costliest + " alone took " + itoa(int(math.Round(100*f.CostliestShare))) + "% of the spend"
	} else {
		f.CostTitle = "Spend across the story"
	}
	n := len(s.Versions)
	switch {
	case f.Complete == 0:
		f.Title = "No finished runs yet"
	case f.AllPassed == 0:
		f.Title = "No agent made it through all " + itoa(n) + " releases"
	case f.AllPassed == f.Complete:
		f.Title = "Every run made it through all " + itoa(n) + " releases"
	default:
		f.Title = itoa(f.AllPassed) + " of " + itoa(f.Complete) + " runs made it through all " + itoa(n) + " releases"
	}
	if f.Cheapest != nil && f.Furthest != nil {
		if f.Cheapest == f.Furthest {
			f.Lead = f.Cheapest.Name + " was both the cheapest to carry through the story, at " + money(f.Cheapest.Cost.Mean) +
				" a run, and passed the most releases" + runsNote(f.Cheapest) + "."
		} else {
			f.Lead = f.Cheapest.Name + " was the cheapest to carry through the story, at " + money(f.Cheapest.Cost.Mean) +
				" a run on average" + runsNote(f.Cheapest) + ". " + f.Furthest.Name + " passed the most releases, " + num(f.Furthest.Passed.Mean) + " of " + itoa(n) + runsNote(f.Furthest) + "."
		}
		if f.FirstBreak != "" {
			f.Lead += " Most runs first broke at " + f.FirstBreak + "."
		}
	}
	return f
}

// runsNote warns when a language's numbers rest on a single run.
func runsNote(l *Lang) string {
	if l.Complete == 1 {
		return " (from a single complete run)"
	}
	return ""
}

func kindOf(v, prev string) string {
	maj, min, _ := split(v)
	if prev == "" {
		if min == 0 && strings.HasSuffix(v, ".0") {
			return "major"
		}
		return "minor"
	}
	pmaj, pmin, _ := split(prev)
	switch {
	case maj != pmaj:
		return "major"
	case min != pmin:
		return "minor"
	default:
		return "patch"
	}
}

func split(v string) (int, int, int) {
	var p [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		n := 0
		for _, c := range s {
			if c < '0' || c > '9' {
				break
			}
			n = n*10 + int(c-'0')
		}
		p[i] = n
	}
	return p[0], p[1], p[2]
}

func semverLess(a, b string) bool {
	a1, a2, a3 := split(a)
	b1, b2, b3 := split(b)
	if a1 != b1 {
		return a1 < b1
	}
	if a2 != b2 {
		return a2 < b2
	}
	return a3 < b3
}
