// Package site builds the public leaderboard of the benchmark: one static
// page with the method drawn at the top and every run below it, filterable
// by story, model, harness version and language. Runs accumulate in a
// committed archive (see Archive), so the page grows as runs are added.
package site

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
	"github.com/baalimago/product-story-testsuite/internal/harness"
	"github.com/baalimago/product-story-testsuite/internal/pricing"
	"github.com/baalimago/product-story-testsuite/internal/pricing/compute"

	"github.com/baalimago/product-story-testsuite/internal/report"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Repo is where the page links to for specs, docs and code.
const Repo = "https://github.com/baalimago/product-story-testsuite"

// Site is everything the page shows.
type Site struct {
	Generated time.Time
	Repo      string
	URL       string // where the site is served, for canonical links and previews
	// Fetch has the page load site.json instead of carrying its data:
	// smaller, but it no longer works opened from disk.
	Fetch    bool
	Releases []Release // the story as it is in specs/ now
	Setup    Setup     // the newest run's conditions, for the method picture
	Tracks   []Track   // newest first
	Langs    []Lang
	Runs     []Run
	// Untested are the harnesses psts can drive that no run in the archive
	// used, and RoundCost what three runs in every language cost on the
	// newest track (the mean run of each language, times three, summed):
	// what it would take to add one of them.
	Untested  []string
	RoundCost float64
	// Combos are the frontier models on the harnesses that can reach them,
	// without those the archive has runs of, each with what three runs in
	// every language would cost: the newest story's measured tokens at the
	// model's list price. CombosCost sums them.
	Combos     []Combo
	CombosCost float64
	// Sims is how alike the runs of one entry are, by track and entry
	// (Track, then "|", then language|model|harness|harness version).
	Sims map[string]Sim
	// Rates are the prices compute is shown at.
	Rates compute.Rates
}

// Sim is the code similarity between the runs of one entry: per version of
// the track the mean over all pairs (nil with fewer than two runs that
// kept their analysis), and every pair at the last version that has one.
type Sim struct {
	Mean   []*float64   `json:"mean"`
	At     string       `json:"at,omitempty"`
	Runs   []string     `json:"runs,omitempty"`
	Matrix [][]*float64 `json:"matrix,omitempty"`
}

// Release is one spec version of the story.
type Release struct {
	Version      string    `json:"version"`
	Kind         string    `json:"kind"` // "major", "minor" or "patch"
	Intro        string    `json:"intro"`
	Quip         string    `json:"quip,omitempty"`
	Changes      []Section `json:"changes,omitempty"`
	NewScenarios []string  `json:"scenarios,omitempty"`
}

// Setup is how a run was set up.
type Setup struct {
	Rounds        int
	Session       string
	ServiceCPUs   string
	ServiceMemory string
	AgentCPUs     string
	AgentMemory   string
	BenchRate     int
	TimeoutMs     float64
	MaxTimeoutPct float64
	Database      bool
}

// Track is a set of runs that can be compared: the same story, prompts,
// session length, database and speed gate. Runs on different tracks did
// different work, so the page never mixes them.
type Track struct {
	Key      string    `json:"key"`
	Label    string    `json:"label"`
	Versions []string  `json:"versions"`
	Majors   []int     `json:"majors"`
	Newest   time.Time `json:"-"`
}

// Lang is a language and its fixed colour slot.
type Lang struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Slot int    `json:"slot"`
}

// Run is one run, as the page needs it. Cells line up with its track's
// versions.
type Run struct {
	Name           string    `json:"name"`
	Started        time.Time `json:"started"`
	Track          string    `json:"track"`
	Lang           string    `json:"lang"`
	Model          string    `json:"model"`
	Harness        string    `json:"harness"`
	HarnessVersion string    `json:"hv"`
	Complete       bool      `json:"complete"`
	Stopped        string    `json:"stopped,omitempty"`
	Cost           float64   `json:"cost"`
	Tokens         int64     `json:"tokens"`
	Hours          float64   `json:"hours"`
	Passed         int       `json:"passed"`
	Streak         int       `json:"streak"`
	Fix            int       `json:"fix"`   // fix rounds, summed
	First          int       `json:"first"` // versions passing tests and speed gate at once
	BuildMinutes   float64   `json:"bm"`
	Crashes        int       `json:"crashes"`
	Code           *Code     `json:"code,omitempty"`
	Compute        Compute   `json:"cpu"`
	Cells          []Cell    `json:"cells"`
	mix            [4]int64  // tokens: input, output, cache write, cache read
}

// Compute is the machine time a run used, from its containers' cgroups:
// CPU minutes of the agent's container (the harness and every build and
// test the agent ran itself), of the graded builds, and of the service and
// its database under the hidden tests and the load test.
type Compute struct {
	Agent   float64 `json:"agent"`
	Build   float64 `json:"build"`
	Service float64 `json:"svc"`
	// USD is all of it, CPU and memory, at the cloud rate.
	USD float64 `json:"usd"`
	// Builds is how many graded builds ran, PerBuild their mean CPU
	// seconds, and CI what Rates.CI.Builds such builds cost on the CI
	// runner.
	Builds   int     `json:"builds"`
	PerBuild float64 `json:"pb"`
	CI       float64 `json:"ci"`
	// Cores is how many CPU cores developing kept busy on average: the
	// agent's container and the graded builds, over the run's wall time.
	Cores float64 `json:"cores"`
}

// Combo is a harness with a model nobody has run it with yet.
type Combo struct {
	Harness, Model string
	Cost           float64
}

// Code is what the run's workspace and agent logs measure, over the whole
// run; absent for a run archived without them.
type Code struct {
	Lines        int      `json:"lines"`     // code lines at the last version
	TestCases    int      `json:"tests"`     // test cases the agent wrote, at the last version
	TestShare    float64  `json:"testshare"` // percent of code lines that are tests
	Dependencies int      `json:"deps"`
	Churn        int      `json:"churn"` // lines added plus removed, summed
	ToolCalls    int      `json:"tools"`
	TestRuns     int      `json:"testruns"`
	HTTPProbes   int      `json:"curl"`
	Builds       int      `json:"builds"`
	Rewrites     int      `json:"rewrites"`
	Regressions  int      `json:"regressions"`
	Survival     *float64 `json:"survival"` // percent of the first version's lines still there
	Touched      float64  `json:"touched"`  // source files touched per version after the first
}

// Cell is one version of one run. Status is "first" (passed on the first
// try), "fixed" (after fix rounds), "slow" (tests pass, failed the speed
// gate), "failed" (tests still failing) or "none" (not reached).
type Cell struct {
	Status  string  `json:"s"`
	Fix     int     `json:"f,omitempty"`
	Why     string  `json:"w,omitempty"`
	Cost    float64 `json:"c"`
	Tokens  int64   `json:"t"`
	Minutes float64 `json:"m"`
	Build   float64 `json:"b"`   // seconds building, all rounds
	CPU     float64 `json:"cpu"` // CPU minutes, every container, all rounds
	// CPU minutes by phase: the agent's container, the graded build, and
	// the service and database under tests and load.
	CPUAgent float64 `json:"ca"`
	CPUBuild float64 `json:"cb"`
	CPUTest  float64 `json:"cs"`
	// CPU seconds the service and its database used under the load test
	// alone: the same requests at the same rate in every run.
	CPULoad float64  `json:"cl"`
	MemMiB  float64  `json:"mem"`
	P99     *float64 `json:"p99"`
	// From the workspace, when the run kept its analysis: code lines at
	// this version, and lines added plus removed since the one before.
	Lines *int `json:"loc,omitempty"`
	Churn *int `json:"ch,omitempty"`
}

// langOrder fixes each language's colour on every build.
var langOrder = []string{"typescript", "rust", "go", "java"}

// Build works out the page from loaded runs and the story's releases.
func Build(d report.Data, releases []Release, now time.Time) Site {
	s := Site{Generated: now.UTC(), Repo: Repo, URL: URL, Releases: releases, Rates: compute.Current}
	steps := map[string][]results.Step{}
	for _, st := range d.Steps {
		steps[st.Run] = append(steps[st.Run], st)
	}
	tracks := map[string]*Track{}
	langs := map[string]string{}
	var newest results.Run
	for _, r := range d.Runs {
		key, label := trackOf(r)
		t := tracks[key]
		if t == nil {
			t = &Track{Key: key, Label: label}
			tracks[key] = t
		}
		for _, v := range r.Versions {
			if !contains(t.Versions, v.Version) {
				t.Versions = append(t.Versions, v.Version)
			}
		}
		if r.Started.After(t.Newest) {
			t.Newest = r.Started
		}
		if r.Started.After(newest.Started) {
			newest = r
		}
		langs[r.Language] = langName(r)
	}
	// A track's columns run to its last version: fill in the versions
	// between from the story, so a run that stopped early still lines up.
	for _, t := range tracks {
		last := ""
		for _, v := range t.Versions {
			if last == "" || semverLess(last, v) {
				last = v
			}
		}
		for _, rel := range releases {
			if !semverLess(last, rel.Version) && !contains(t.Versions, rel.Version) {
				t.Versions = append(t.Versions, rel.Version)
			}
		}
		sort.Slice(t.Versions, func(i, j int) bool { return semverLess(t.Versions[i], t.Versions[j]) })
		prev := ""
		for i, v := range t.Versions {
			if prev == "" || kindOf(v, prev) == "major" {
				t.Majors = append(t.Majors, i)
			}
			prev = v
		}
		s.Tracks = append(s.Tracks, *t)
	}
	sort.Slice(s.Tracks, func(i, j int) bool { return s.Tracks[i].Newest.After(s.Tracks[j].Newest) })

	var others []string
	for k := range langs {
		if indexOf(langOrder, k) < 0 {
			others = append(others, k)
		}
	}
	sort.Strings(others)
	for _, k := range append(append([]string{}, langOrder...), others...) {
		if n, ok := langs[k]; ok {
			slot := indexOf(langOrder, k)
			if slot < 0 {
				slot = len(langOrder)
			}
			s.Langs = append(s.Langs, Lang{Key: k, Name: n, Slot: slot})
		}
	}

	groups := map[string][]analysis.Run{}
	names := map[string][]string{}
	trackOfGroup := map[string]*Track{}
	for _, r := range d.Runs {
		key, _ := trackOf(r)
		a := d.Analysis[r.Run]
		run := buildRun(r, steps[r.Run], tracks[key], a)
		s.Runs = append(s.Runs, run)
		if len(a.Versions) > 0 {
			k := key + "|" + strings.Join([]string{run.Lang, run.Model, run.Harness, run.HarnessVersion}, "|")
			groups[k] = append(groups[k], a)
			names[k] = append(names[k], r.Run)
			trackOfGroup[k] = tracks[key]
		}
	}
	s.Sims = map[string]Sim{}
	for k, as := range groups {
		if len(as) < 2 {
			continue
		}
		s.Sims[k] = simOf(as, names[k], trackOfGroup[k].Versions)
	}
	sort.SliceStable(s.Runs, func(i, j int) bool { return s.Runs[i].Started.Before(s.Runs[j].Started) })
	s.Setup = setupOf(newest)

	used := map[string]bool{}
	for _, r := range s.Runs {
		used[r.Harness] = true
	}
	for _, h := range harness.Names() {
		if !used[h] {
			s.Untested = append(s.Untested, h)
		}
	}
	if len(s.Tracks) > 0 {
		sum, n := map[string]float64{}, map[string]int{}
		mix := map[string]*[4]float64{}
		for _, r := range s.Runs {
			if r.Track == s.Tracks[0].Key && r.Complete {
				sum[r.Lang] += r.Cost
				n[r.Lang]++
				if mix[r.Lang] == nil {
					mix[r.Lang] = &[4]float64{}
				}
				for i, t := range r.mix {
					mix[r.Lang][i] += float64(t)
				}
			}
		}
		// round is the tokens of three runs in every language.
		var round [4]int64
		for l, c := range sum {
			s.RoundCost += 3 * c / float64(n[l])
			for i, t := range mix[l] {
				round[i] += int64(3 * t / float64(n[l]))
			}
		}
		ran := map[string]bool{}
		for _, r := range s.Runs {
			ran[r.Harness+"|"+r.Model] = true
		}
		for _, name := range harness.Names() {
			h, err := harness.Get(name)
			if err != nil {
				continue
			}
			seen := map[string]bool{}
			for _, a := range h.Spec().Auth {
				for _, m := range pricing.Frontier(a.Upstream) {
					p, ok := pricing.Lookup(m)
					if !ok || seen[m] || ran[name+"|"+m] {
						continue
					}
					seen[m] = true
					c := p.Estimate(round[0], round[1], round[2], round[3])
					s.Combos = append(s.Combos, Combo{Harness: name, Model: m, Cost: c})
					s.CombosCost += c
				}
			}
		}
	}
	return s
}

// trackOf is the comparison key of a run, and how the page names it.
func trackOf(r results.Run) (string, string) {
	session := r.Session
	if session == "" {
		session = "run"
	}
	first := "1.0.0"
	if len(r.Versions) > 0 {
		first = r.Versions[0].Version
	}
	db := r.Database != ""
	state := r.State
	if state == "" {
		state = "kept"
	}
	key := strings.Join([]string{
		r.Prompts, session, state, strconv.FormatBool(db), strconv.Itoa(r.BenchRate),
		strconv.FormatFloat(r.BenchTimeoutSeconds, 'f', -1, 64), strconv.Itoa(r.Rounds), first,
	}, "|")
	label := "Prompt " + r.Prompts + " · new session per " + session
	if state == "fresh" {
		label += ", harness state wiped"
	}
	if db {
		label += " · Postgres"
	}
	if r.BenchTimeoutSeconds > 0 {
		label += " · " + strconv.FormatFloat(r.BenchTimeoutSeconds*1000, 'f', -1, 64) + " ms gate"
	}
	return key, label
}

// simOf compares the runs of one entry at every version.
func simOf(as []analysis.Run, names []string, versions []string) Sim {
	out := Sim{Mean: make([]*float64, len(versions))}
	for vi, ver := range versions {
		m := make([][]*float64, len(as))
		sum, n := 0.0, 0
		for i := range as {
			m[i] = make([]*float64, len(as))
			a, okA := as[i].Find(ver)
			for j := range as {
				b, okB := as[j].Find(ver)
				if !okA || !okB || i == j {
					continue
				}
				v := round(100*analysis.Similarity(a, b), 1)
				m[i][j] = &v
				if i < j {
					sum += v
					n++
				}
			}
		}
		if n == 0 {
			continue
		}
		mean := round(sum/float64(n), 1)
		out.Mean[vi] = &mean
		out.At, out.Runs, out.Matrix = ver, names, m
	}
	return out
}

func buildRun(r results.Run, steps []results.Step, t *Track, a analysis.Run) Run {
	out := Run{
		Name: r.Run, Started: r.Started, Track: t.Key, Lang: r.Language, Model: r.MainModel(), Harness: r.Harness,
		HarnessVersion: harnessVersion(r.HarnessVersion), Complete: r.Stopped == "", Stopped: r.Stopped,
		Cost: round(r.HarnessCostUSD, 2), Tokens: r.TokensTotal, Hours: round(r.AgentSeconds/3600, 2),
		Crashes: r.ServiceCrashes, Code: codeOf(a),
		mix: [4]int64{r.TokensInput, r.TokensOutput, r.TokensCacheWrite, r.TokensCacheRead},
	}
	out.Compute = computeOf(steps, compute.Current)
	if r.Seconds > 0 {
		out.Compute.Cores = round((out.Compute.Agent+out.Compute.Build)*60/r.Seconds, 3)
	}
	cpu := map[string]float64{}
	phase := map[string]*[4]float64{}
	for _, st := range steps {
		cpu[st.Version] += st.CPUSeconds + st.DBCPUSeconds
		p := phase[st.Version]
		if p == nil {
			p = &[4]float64{}
			phase[st.Version] = p
		}
		switch st.Phase {
		case results.PhaseAgent:
			p[0] += st.CPUSeconds
		case results.PhaseBuild:
			p[1] += st.CPUSeconds
		default:
			p[2] += st.CPUSeconds + st.DBCPUSeconds
			if st.Phase == results.PhaseBench {
				p[3] += st.CPUSeconds + st.DBCPUSeconds
			}
		}
	}
	build := 0.0
	by := map[string]results.Version{}
	for _, v := range r.Versions {
		by[v.Version] = v
	}
	broken := false
	for _, ver := range t.Versions {
		v, ok := by[ver]
		if !ok {
			out.Cells = append(out.Cells, Cell{Status: "none"})
			continue
		}
		c := Cell{
			Fix: v.FixRounds, Cost: round(v.HarnessCostUSD, 3), Tokens: v.TokensTotal,
			Minutes: round(v.AgentSeconds/60, 1), Build: round(v.BuildSeconds, 1),
			MemMiB: round(float64(v.ServicePeakMem)/(1<<20), 1), CPU: round(cpu[ver]/60, 2),
		}
		if p := phase[ver]; p != nil {
			c.CPUAgent, c.CPUBuild, c.CPUTest, c.CPULoad = round(p[0]/60, 2), round(p[1]/60, 2), round(p[2]/60, 2), round(p[3], 1)
		}
		build += v.BuildSeconds
		out.Fix += v.FixRounds
		if v.FirstTryGate {
			out.First++
		}
		if av, ok := a.Find(ver); ok {
			lines, churn := av.CodeLines, av.Added+av.Removed
			c.Lines, c.Churn = &lines, &churn
		}
		for _, b := range v.Bench {
			if b.Scenario == "mixed" {
				p := round(b.P99Ms, 2)
				c.P99 = &p
			}
		}
		switch {
		case v.Passed && v.FixRounds == 0:
			c.Status = "first"
		case v.Passed:
			c.Status = "fixed"
		case v.TooSlow:
			c.Status, c.Why = "slow", slowWhy(steps, ver)
		default:
			c.Status, c.Why = "failed", failedWhy(v, steps)
		}
		if v.Passed {
			out.Passed++
			if !broken {
				out.Streak++
			}
		} else {
			broken = true
		}
		out.Cells = append(out.Cells, c)
	}
	out.BuildMinutes = round(build/60, 1)
	return out
}

// computeOf sums a run's steps into the machine time it used.
func computeOf(steps []results.Step, r compute.Rates) Compute {
	var c Compute
	var cpu, mem, buildCPU float64
	for _, st := range steps {
		cpu += st.CPUSeconds + st.DBCPUSeconds
		mem += st.MemGiBSeconds
		switch st.Phase {
		case results.PhaseAgent:
			c.Agent += st.CPUSeconds
		case results.PhaseBuild:
			c.Build += st.CPUSeconds
			buildCPU += st.CPUSeconds
			c.Builds++
		default:
			c.Service += st.CPUSeconds + st.DBCPUSeconds
		}
	}
	c.Agent, c.Build, c.Service = round(c.Agent/60, 1), round(c.Build/60, 1), round(c.Service/60, 1)
	c.USD = round(r.Cost(cpu, mem), 4)
	if c.Builds > 0 {
		c.PerBuild = round(buildCPU/float64(c.Builds), 1)
		c.CI = round(r.CIBuild(buildCPU/float64(c.Builds))*float64(r.CI.Builds), 2)
	}
	return c
}

// codeOf sums up a run's analysis; nil when there is none.
func codeOf(a analysis.Run) *Code {
	last, ok := a.Last()
	if !ok {
		return nil
	}
	c := &Code{Lines: last.CodeLines, TestCases: last.TestCases, Dependencies: last.Dependencies}
	if last.CodeLines > 0 {
		c.TestShare = round(100*float64(last.TestLines)/float64(last.CodeLines), 1)
	}
	touched := 0
	for i, v := range a.Versions {
		c.Churn += v.Added + v.Removed
		c.ToolCalls += v.ToolCalls
		c.TestRuns += v.TestRuns
		c.HTTPProbes += v.HTTPProbes
		c.Builds += v.Builds
		c.Regressions += v.Regressions
		if v.Rewrite {
			c.Rewrites++
		}
		if i > 0 {
			touched += v.FilesTouched
		}
	}
	if n := len(a.Versions); n > 1 {
		c.Touched = round(float64(touched)/float64(n-1), 1)
		if s := a.Versions[0].Survival; !math.IsNaN(s) {
			p := round(100*s, 1)
			c.Survival = &p
		}
	}
	return c
}

var versionNum = regexp.MustCompile(`\d+(\.\d+)+`)

// harnessVersion keeps the version number of "2.1.333 (Claude Code)".
func harnessVersion(s string) string {
	if v := versionNum.FindString(s); v != "" {
		return v
	}
	return strings.TrimSpace(s)
}

func setupOf(r results.Run) Setup {
	s := Setup{
		Rounds: r.Rounds, Session: r.Session, ServiceCPUs: r.ServiceCPUs, ServiceMemory: r.ServiceMemory,
		AgentCPUs: r.AgentCPUs, AgentMemory: r.AgentMemory, BenchRate: r.BenchRate,
		TimeoutMs: r.BenchTimeoutSeconds * 1000, MaxTimeoutPct: r.BenchMaxTimeoutPct, Database: r.Database != "",
	}
	if s.Session == "" {
		s.Session = "run"
	}
	if s.Rounds == 0 {
		s.Rounds = 3
	}
	if s.TimeoutMs == 0 {
		s.TimeoutMs = 100
	}
	if s.MaxTimeoutPct == 0 {
		s.MaxTimeoutPct = 1
	}
	if s.BenchRate == 0 {
		s.BenchRate = 200
	}
	return s
}

func langName(r results.Run) string {
	if f := strings.Fields(r.LanguageName); len(f) > 0 {
		return f[0]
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
			if f := strings.Fields(strings.TrimPrefix(d, "seeding: ")); len(f) >= 2 {
				return "seeding timed out at " + f[0] + " " + strings.TrimSuffix(f[1], ":")
			}
			return "seeding timed out"
		}
		if len(d) > 120 {
			d = d[:119] + "…"
		}
		return d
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
	n := v.TestsTotal - v.FinalPassed
	if n == 1 {
		return "1 of " + strconv.Itoa(v.TestsTotal) + " tests failing"
	}
	return strconv.Itoa(n) + " of " + strconv.Itoa(v.TestsTotal) + " tests failing"
}

func round(v float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(v*p) / p
}

func contains(xs []string, x string) bool { return indexOf(xs, x) >= 0 }

func indexOf(xs []string, x string) int {
	for i, s := range xs {
		if s == x {
			return i
		}
	}
	return -1
}

func kindOf(v, prev string) string {
	if prev == "" {
		return "major"
	}
	maj, min, _ := split(v)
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
