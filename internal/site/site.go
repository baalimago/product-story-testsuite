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

	"github.com/baalimago/product-story-testsuite/internal/report"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Repo is where the page links to for specs, docs and code.
const Repo = "https://github.com/baalimago/product-story-testsuite"

// Site is everything the page shows.
type Site struct {
	Generated time.Time
	Repo      string
	Releases  []Release // the story as it is in specs/ now
	Setup     Setup     // the newest run's conditions, for the method picture
	Tracks    []Track   // newest first
	Langs     []Lang
	Runs      []Run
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
	Cells          []Cell    `json:"cells"`
}

// Cell is one version of one run. Status is "first" (passed on the first
// try), "fixed" (after fix rounds), "slow" (tests pass, failed the speed
// gate), "failed" (tests still failing) or "none" (not reached).
type Cell struct {
	Status  string   `json:"s"`
	Fix     int      `json:"f,omitempty"`
	Why     string   `json:"w,omitempty"`
	Cost    float64  `json:"c"`
	Tokens  int64    `json:"t"`
	Minutes float64  `json:"m"`
	MemMiB  float64  `json:"mem"`
	P99     *float64 `json:"p99"`
}

// langOrder fixes each language's colour on every build.
var langOrder = []string{"typescript", "rust", "go", "java"}

// Build works out the page from loaded runs and the story's releases.
func Build(d report.Data, releases []Release, now time.Time) Site {
	s := Site{Generated: now.UTC(), Repo: Repo, Releases: releases}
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

	for _, r := range d.Runs {
		key, _ := trackOf(r)
		s.Runs = append(s.Runs, buildRun(r, steps[r.Run], tracks[key]))
	}
	sort.SliceStable(s.Runs, func(i, j int) bool { return s.Runs[i].Started.Before(s.Runs[j].Started) })
	s.Setup = setupOf(newest)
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
	key := strings.Join([]string{r.Prompts, session, state, strconv.FormatBool(db), strconv.Itoa(r.BenchRate),
		strconv.FormatFloat(r.BenchTimeoutSeconds, 'f', -1, 64), strconv.Itoa(r.Rounds), first}, "|")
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

func buildRun(r results.Run, steps []results.Step, t *Track) Run {
	out := Run{
		Name: r.Run, Started: r.Started, Track: t.Key, Lang: r.Language, Model: r.MainModel(), Harness: r.Harness,
		HarnessVersion: harnessVersion(r.HarnessVersion), Complete: r.Stopped == "", Stopped: r.Stopped,
		Cost: round(r.HarnessCostUSD, 2), Tokens: r.TokensTotal, Hours: round(r.AgentSeconds/3600, 2),
	}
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
		c := Cell{Fix: v.FixRounds, Cost: round(v.HarnessCostUSD, 3), Tokens: v.TokensTotal,
			Minutes: round(v.AgentSeconds/60, 1), MemMiB: round(float64(v.ServicePeakMem)/(1<<20), 1)}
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
	return out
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
