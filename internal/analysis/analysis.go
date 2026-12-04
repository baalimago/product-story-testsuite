// Package analysis looks at what an agent produced and how it worked, after
// the run: the code in the workspace at each version's git tag (size,
// tests, dependencies, churn, a fingerprint for comparing solutions) and
// the agent's tool use from its session logs (how often it built, ran
// tests or poked the service with curl).
//
// Nothing here is needed to grade a run, so it is computed by psts report
// from the results directory and can be re-run as the metrics improve.
package analysis

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	_ "github.com/baalimago/product-story-testsuite/harnesses"
)

// Run is the analysis of one run, one entry per spec version that has a
// tag in the workspace.
type Run struct {
	Versions []Version
}

// Version is one spec version: the code as tagged after its last round,
// and the agent's work over all of its rounds.
type Version struct {
	Version string `json:"version"`
	Code
	Agent
	Change
	print fingerprint
	// sketch is print cut down to what the archive keeps; a version read
	// from the archive has only this.
	sketch sketch
}

// Find returns the version's analysis.
func (r Run) Find(version string) (Version, bool) {
	for _, v := range r.Versions {
		if v.Version == version {
			return v, true
		}
	}
	return Version{}, false
}

// Last is the newest version analysed.
func (r Run) Last() (Version, bool) {
	if len(r.Versions) == 0 {
		return Version{}, false
	}
	return r.Versions[len(r.Versions)-1], true
}

// Load analyses the run in dir for the given versions, oldest first. A
// directory without a workspace gives the analysis saved beside run.json
// (see Save: the leaderboard archive), or failing that an empty Run and no
// error; logs are optional too.
func Load(ctx context.Context, dir string, versions []string) (Run, error) {
	var out Run
	ws := filepath.Join(dir, "workspace")
	if _, err := os.Stat(filepath.Join(ws, ".git")); err != nil && historyOf(ws) == "" {
		saved, _, err := read(dir)
		return saved, err
	}
	tags, err := gitTags(ctx, ws)
	if err != nil {
		return out, err
	}
	h := runHarness(dir)
	prev := ""
	for _, v := range versions {
		if !tags[v] {
			continue
		}
		files, err := readTree(ctx, ws, v)
		if err != nil {
			return out, fmt.Errorf("%s at %s: %w", ws, v, err)
		}
		av := Version{Version: v, Code: measure(files), print: fingerprintOf(files)}
		av.sketch = sketchOf(av.print)
		av.Added, av.Removed, err = churn(ctx, ws, prev, v)
		if err != nil {
			return out, fmt.Errorf("%s at %s: %w", ws, v, err)
		}
		av.Agent = agentLogs(filepath.Join(dir, "logs"), v, h)
		out.Versions = append(out.Versions, av)
		prev = v
	}
	if err := changes(ctx, dir, ws, &out); err != nil {
		return out, fmt.Errorf("%s: %w", ws, err)
	}
	return out, nil
}

// Similarity compares two versions' code: the share of five-token
// sequences the two solutions have in common (Jaccard), after comments,
// layout and string contents are dropped. 1 is the same code; two
// independent solutions to the same task in the same language score low,
// but not zero. Versions read from the archive are compared by their
// sketches, which gives the same number to within about two points.
func Similarity(a, b Version) float64 {
	if a.print != nil && b.print != nil {
		return a.print.jaccard(b.print)
	}
	return a.sketch.jaccard(b.sketch)
}

// ---- reading the workspace ----------------------------------------------------

// file is one tracked file at a tag.
type file struct {
	path string
	data []byte
}

// historyOf is psts's repository beside the workspace ws ("history.git",
// see run.HistoryDir), or "" for a run made before the two were separate:
// then the workspace is the repository.
func historyOf(ws string) string {
	h := filepath.Join(filepath.Dir(ws), "history.git")
	if st, err := os.Stat(h); err == nil && st.IsDir() {
		return h
	}
	return ""
}

// gitCmd is a git command on the record of the run whose workspace is ws.
func gitCmd(ctx context.Context, ws string, args ...string) *exec.Cmd {
	if h := historyOf(ws); h != "" {
		// The command runs elsewhere, so a relative path would miss.
		if abs, err := filepath.Abs(h); err == nil {
			h = abs
		}
		// The record names the work tree it was made with, which is gone
		// when the run was copied from another machine: name this one.
		tree := ws
		if abs, err := filepath.Abs(ws); err == nil {
			tree = abs
		}
		cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + h, "--work-tree=" + tree}, args...)...)
		cmd.Dir = filepath.Dir(ws)
		return cmd
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = ws
	return cmd
}

func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := gitCmd(ctx, dir, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func gitTags(ctx context.Context, ws string) (map[string]bool, error) {
	out, err := git(ctx, ws, "tag", "--list")
	if err != nil {
		return nil, err
	}
	tags := map[string]bool{}
	for _, t := range strings.Fields(string(out)) {
		tags[t] = true
	}
	return tags, nil
}

// ours are the files psts puts in the workspace, not the agent.
func ours(path string) bool {
	return path == "TASK.md" || path == "REPORT.md" || strings.HasPrefix(path, "SPEC/")
}

// readTree reads every tracked file at tag that the agent wrote.
func readTree(ctx context.Context, ws, tag string) ([]file, error) {
	out, err := git(ctx, ws, "ls-tree", "-r", "-z", tag)
	if err != nil {
		return nil, err
	}
	var files []file
	var blobs []string
	for _, entry := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		meta, path, ok := strings.Cut(entry, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 || f[1] != "blob" || ours(path) || vendored(path) {
			continue
		}
		files = append(files, file{path: path})
		blobs = append(blobs, f[2])
	}
	if len(blobs) == 0 {
		return files, nil
	}
	cmd := gitCmd(ctx, ws, "cat-file", "--batch")
	cmd.Stdin = strings.NewReader(strings.Join(blobs, "\n") + "\n")
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git cat-file: %w", err)
	}
	rd := bufio.NewReader(bytes.NewReader(raw))
	for i := range files {
		header, err := rd.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file: %w", err)
		}
		f := strings.Fields(header)
		if len(f) != 3 {
			return nil, fmt.Errorf("git cat-file: unexpected %q", header)
		}
		n, err := strconv.Atoi(f[2])
		if err != nil {
			return nil, fmt.Errorf("git cat-file: unexpected %q", header)
		}
		files[i].data = make([]byte, n)
		if _, err := io.ReadFull(rd, files[i].data); err != nil {
			return nil, err
		}
		if _, err := rd.ReadByte(); err != nil { // the newline after each object
			return nil, err
		}
	}
	return files, nil
}

// vendored are dependency and build output folders, in case an agent
// commits them: not code it wrote.
func vendored(path string) bool {
	for _, dir := range []string{"node_modules/", "target/", "vendor/", "dist/", "build/", ".gradle/", ".mvn/"} {
		if strings.HasPrefix(path, dir) || strings.Contains(path, "/"+dir) {
			return true
		}
	}
	return false
}

// emptyTree is git's id for a tree with nothing in it.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// churn is the lines added and removed in the agent's files since the
// previous version's tag (or since nothing, for the first).
func churn(ctx context.Context, ws, from, to string) (added, removed int, err error) {
	if from == "" {
		from = emptyTree
	}
	out, err := git(ctx, ws, "diff", "--numstat", "-z", from, to, "--", ".", ":(exclude)SPEC", ":(exclude)TASK.md", ":(exclude)REPORT.md")
	if err != nil {
		return 0, 0, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		f := strings.Fields(rec)
		if len(f) < 2 || vendored(f[len(f)-1]) {
			continue
		}
		a, errA := strconv.Atoi(f[0]) // "-" for binary files
		r, errR := strconv.Atoi(f[1])
		if errA == nil && errR == nil {
			added += a
			removed += r
		}
	}
	return added, removed, nil
}
