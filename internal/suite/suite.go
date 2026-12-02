// Package suite is the hidden test framework: a registry of version-gated
// black-box HTTP tests, a client that checks every response against the
// step's OpenAPI spec, and a report that groups failures by root cause so
// they can be handed back to the agent as a short bug list.
package suite

import (
	"fmt"
	"regexp"
	"sort"
	"time"
)

// Test is one black-box check against a running service.
type Test struct {
	// ID is stable across versions, e.g. "v1/dogs/create/returns-201".
	ID string
	// Title is a one-line description written for the agent to read.
	Title string
	// Rule quotes or paraphrases the spec text the test enforces.
	Rule string
	// Since is the first version the test applies to.
	Since string
	// Until is the first version it no longer applies to (exclusive), or "".
	Until string
	// Setup tests run before all others, whatever the filter: logging in,
	// say. Later tests rely on what they leave behind.
	Setup bool
	// Mount, when set, runs the test against an older API that a newer
	// version still serves under a path prefix.
	Mount *Mount
	Run   func(t *T)
}

// Mount is an older API kept alive inside newer versions: from version
// From on, the test runs against Prefix, checked against the spec of As
// (and t.Version() is As).
type Mount struct {
	From, Prefix, As string
}

func (tc Test) AppliesTo(v Version) bool {
	if v.Compare(MustVersion(tc.Since)) < 0 {
		return false
	}
	return tc.Until == "" || v.Compare(MustVersion(tc.Until)) < 0
}

var registry []Test

var resets []func()

// OnReset registers fn to run before every run. A test package that keeps
// counters registers one, so no run starts from another's state.
func OnReset(fn func()) { resets = append(resets, fn) }

// Reset puts the test packages back to their starting state. psts grade
// calls it at the start of each run.
func Reset() {
	for _, fn := range resets {
		fn()
	}
}

// Add registers tests. Call from init() in a test package.
func Add(tests ...Test) {
	for _, tc := range tests {
		if tc.ID == "" || tc.Title == "" || tc.Since == "" || tc.Run == nil {
			panic(fmt.Sprintf("suite.Add: test %q is missing ID, Title, Since or Run", tc.ID))
		}
		MustVersion(tc.Since)
		if tc.Mount != nil {
			MustVersion(tc.Mount.From)
			MustVersion(tc.Mount.As)
		}
		if tc.Until != "" {
			MustVersion(tc.Until)
		}
		for _, existing := range registry {
			if existing.ID == tc.ID {
				panic("suite.Add: duplicate test ID " + tc.ID)
			}
		}
		registry = append(registry, tc)
	}
}

// Select returns the tests that apply to v and match the filter, in ID order.
func Select(v Version, filter *regexp.Regexp) []Test {
	var out []Test
	for _, tc := range registry {
		if tc.AppliesTo(v) && (tc.Setup || filter == nil || filter.MatchString(tc.ID)) {
			out = append(out, tc)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Setup != out[j].Setup {
			return out[i].Setup
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Result is the outcome of one test.
type Result struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Passed   bool          `json:"passed"`
	Failures []Failure     `json:"failures,omitempty"`
	Duration time.Duration `json:"duration_ns"`
}

// abort is panicked by fatal assertions and recovered by the runner.
type abort struct{}

// Run executes the tests sequentially against env.
func Run(env *Env, tests []Test) []Result {
	results := make([]Result, 0, len(tests))
	for _, tc := range tests {
		results = append(results, runOne(env, tc))
	}
	return results
}

func runOne(env *Env, tc Test) (res Result) {
	start := time.Now()
	if m := tc.Mount; m != nil && env.Version.AtLeast(m.From) {
		mounted, err := env.Mounted(m.Prefix, MustVersion(m.As))
		if err != nil {
			return Result{ID: tc.ID, Title: tc.Title, Failures: []Failure{{
				TestID: tc.ID, Kind: KindHarness, Message: "mount " + m.Prefix + ": " + err.Error(),
				GroupKey: "harness-mount|" + m.Prefix,
			}}}
		}
		env = mounted
	}
	t := &T{env: env, test: tc}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(abort); !ok {
				t.record(Failure{
					Kind:     KindHarness,
					Message:  fmt.Sprintf("test crashed: %v", r),
					GroupKey: "harness-crash|" + tc.ID,
				})
			}
		}
		res = Result{
			ID:       tc.ID,
			Title:    tc.Title,
			Passed:   len(t.failures) == 0,
			Failures: t.failures,
			Duration: time.Since(start),
		}
	}()
	tc.Run(t)
	return
}

// Latest is the newest version any test starts at: versions after it have no
// tests of their own yet.
func Latest() (Version, bool) {
	var latest Version
	for _, tc := range registry {
		if v := MustVersion(tc.Since); v.Compare(latest) > 0 {
			latest = v
		}
	}
	return latest, len(registry) > 0
}
