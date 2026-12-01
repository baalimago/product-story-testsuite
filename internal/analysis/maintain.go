package analysis

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// RewriteBelow is the share of the previous version's code (as five-token
// sequences) under which a version counts as a rewrite: most of the old
// code is gone, not changed or added to.
const RewriteBelow = 0.4

// Change is how the code moved from the previous version to this one: what
// keeping a codebase alive costs, as opposed to writing one.
type Change struct {
	// Source files added, changed or removed since the previous version.
	FilesTouched int `json:"files_touched"`
	// Lines changed in SPEC/openapi.yaml: how big the asked-for change was.
	SpecLines int `json:"spec_lines_changed"`
	// The share of the previous version's code still in this one (NaN for
	// the first), and whether it is low enough to call the version a
	// rewrite. Adding code doesn't lower it; replacing code does.
	Kept    float64 `json:"kept_from_previous"`
	Rewrite bool    `json:"rewrite"`
	// Of the source lines this version added, the share still there at the
	// last version (NaN when it added none): code built to last survives.
	Survival float64 `json:"survival"`
	// Tests that passed at the end of the previous version and fail on this
	// version's first try, though they still apply: what a change broke.
	Regressions int `json:"regressions"`
}

// changes fills in Change for every version of r, from the workspace ws and
// the reports in dir.
func changes(ctx context.Context, dir, ws string, r *Run) error {
	alive, added, err := survival(ctx, ws, r)
	if err != nil {
		return err
	}
	for i := range r.Versions {
		v := &r.Versions[i]
		prev := ""
		v.Kept = math.NaN()
		if i > 0 {
			prev = r.Versions[i-1].Version
			v.Kept = r.Versions[i-1].print.kept(v.print)
			v.Rewrite = v.Kept < RewriteBelow
		}
		if v.FilesTouched, err = touched(ctx, ws, prev, v.Version); err != nil {
			return err
		}
		if v.SpecLines, err = specLines(ctx, ws, prev, v.Version); err != nil {
			return err
		}
		v.Survival = math.NaN()
		if n := added[v.Version]; n > 0 {
			v.Survival = float64(alive[v.Version]) / float64(n)
		}
		if prev != "" {
			v.Regressions = regressions(filepath.Join(dir, "reports"), prev, v.Version)
		}
	}
	return nil
}

func isSource(p string) bool {
	_, ok := sources[path.Ext(p)]
	return ok && !vendored(p) && !ours(p)
}

// diffFrom is the base to diff a version against: the previous tag, or
// nothing.
func diffFrom(prev string) string {
	if prev == "" {
		return emptyTree
	}
	return prev
}

func touched(ctx context.Context, ws, prev, v string) (int, error) {
	out, err := git(ctx, ws, "diff", "--name-only", "-z", diffFrom(prev), v)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" && isSource(p) {
			n++
		}
	}
	return n, nil
}

func specLines(ctx context.Context, ws, prev, v string) (int, error) {
	out, err := git(ctx, ws, "diff", "--numstat", diffFrom(prev), v, "--", "SPEC/openapi.yaml")
	if err != nil {
		return 0, err
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return 0, nil
	}
	a, _ := strconv.Atoi(f[0])
	d, _ := strconv.Atoi(f[1])
	return a + d, nil
}

// survival counts, per version, the source lines it added and how many of
// them are still there at the last version, by git blame.
func survival(ctx context.Context, ws string, r *Run) (alive, added map[string]int, err error) {
	alive, added = map[string]int{}, map[string]int{}
	if len(r.Versions) == 0 {
		return alive, added, nil
	}
	// Which version each commit belongs to: the commits after the previous
	// tag, up to and including the version's own.
	of := map[string]string{}
	prev := ""
	for _, v := range r.Versions {
		args := []string{"rev-list", v.Version}
		if prev != "" {
			args = append(args, "^"+prev)
		}
		out, err := git(ctx, ws, args...)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range strings.Fields(string(out)) {
			of[c] = v.Version
		}
		out, err = git(ctx, ws, "diff", "--numstat", "-z", diffFrom(prev), v.Version)
		if err != nil {
			return nil, nil, err
		}
		for _, rec := range strings.Split(string(out), "\x00") {
			f := strings.Fields(rec)
			if len(f) < 3 || !isSource(f[2]) {
				continue
			}
			if a, err := strconv.Atoi(f[0]); err == nil {
				added[v.Version] += a
			}
		}
		prev = v.Version
	}
	last := r.Versions[len(r.Versions)-1].Version
	out, err := git(ctx, ws, "ls-tree", "-r", "--name-only", "-z", last)
	if err != nil {
		return nil, nil, err
	}
	for _, p := range strings.Split(string(out), "\x00") {
		if p == "" || !isSource(p) {
			continue
		}
		blame, err := git(ctx, ws, "blame", "--porcelain", last, "--", p)
		if err != nil {
			continue // a file git can't blame (binary, say)
		}
		sc := bufio.NewScanner(bytes.NewReader(blame))
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			// A header line: <40 hex> <orig line> <final line> [<group size>].
			line := sc.Text()
			f := strings.Fields(line)
			if len(f) >= 3 && len(f[0]) == 40 && !strings.HasPrefix(line, "\t") {
				if v, ok := of[f[0]]; ok {
					alive[v]++
				}
			}
		}
	}
	return alive, added, nil
}

// result is the part of a report's JSON that regressions needs.
type result struct {
	Results []struct {
		ID     string `json:"id"`
		Passed bool   `json:"passed"`
	} `json:"results"`
}

func readResults(p string) (map[string]bool, bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var r result
	if json.Unmarshal(b, &r) != nil {
		return nil, false
	}
	out := map[string]bool{}
	for _, t := range r.Results {
		out[t.ID] = t.Passed
	}
	return out, true
}

// regressions counts the tests that passed in prev's last round and fail
// in v's first.
func regressions(reports, prev, v string) int {
	var before map[string]bool
	for round := 0; ; round++ {
		r, ok := readResults(filepath.Join(reports, prev+"-r"+strconv.Itoa(round)+".json"))
		if !ok {
			break
		}
		before = r
	}
	after, ok := readResults(filepath.Join(reports, v+"-r0.json"))
	if before == nil || !ok {
		return 0
	}
	n := 0
	for id, passed := range after {
		if !passed && before[id] {
			n++
		}
	}
	return n
}
