package run

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// HistoryDir is the folder, beside a run's workspace, that holds psts's
// own record of it as a git repository.
const HistoryDir = "history.git"

// workspace is the agent's working folder. psts commits every step to its
// own repository beside it (HistoryDir), so the history shows what the
// agent did for each version and round. The agent never sees that
// repository: whether it uses version control in its workspace is its own
// choice, and a .git folder it makes there is left alone and not recorded.
type workspace struct{ dir, history string }

func newWorkspace(ctx context.Context, dir string) (*workspace, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	w := &workspace{dir: dir, history: filepath.Join(filepath.Dir(dir), HistoryDir)}
	if err := w.git(ctx, "init", "-q", "-b", "main"); err != nil {
		return nil, err
	}
	return w, nil
}

// cmd is a git command on psts's repository, with the workspace as its
// work tree.
func (w *workspace) cmd(ctx context.Context, args ...string) *exec.Cmd {
	args = append([]string{"--git-dir=" + w.history, "--work-tree=" + w.dir}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = w.dir
	return cmd
}

func (w *workspace) git(ctx context.Context, args ...string) error {
	cfg := []string{"-c", "user.name=psts", "-c", "user.email=psts@localhost", "-c", "commit.gpgsign=false"}
	if out, err := w.cmd(ctx, append(cfg, args...)...).CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, out)
	}
	return nil
}

// historyArgs are the git arguments that select the record of the run
// whose workspace is ws: psts's repository beside it, or, for a run made
// before the two were separate, the workspace itself.
func historyArgs(ws string) []string {
	if h := filepath.Join(filepath.Dir(ws), HistoryDir); isDir(h) {
		return []string{"--git-dir=" + h}
	}
	return []string{"-C", ws}
}

// commit records everything in the workspace; nothing to commit is fine.
func (w *workspace) commit(ctx context.Context, msg string) error {
	if err := w.git(ctx, "add", "-A"); err != nil {
		return err
	}
	return w.git(ctx, "commit", "-q", "--allow-empty", "-m", msg)
}

// restore replaces the workspace's files with those of another workspace
// at one of its tags.
func (w *workspace) restore(ctx context.Context, from, tag string) error {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(w.dir, e.Name())); err != nil {
			return err
		}
	}
	// A reference implementation is kept as one plain directory per version,
	// versions/<version>, beside where a run's workspace would be.
	if dir := filepath.Join(filepath.Dir(from), "versions", tag); isDir(dir) {
		out, err := exec.CommandContext(ctx, "cp", "-a", dir+"/.", w.dir).CombinedOutput()
		if err != nil {
			return fmt.Errorf("copy %s: %w\n%s", dir, err, out)
		}
		return nil
	}
	archive := exec.CommandContext(ctx, "git", append(historyArgs(from), "archive", "--format=tar", tag)...)
	untar := exec.CommandContext(ctx, "tar", "-x", "-C", w.dir)
	var errs bytes.Buffer
	archive.Stderr, untar.Stderr = &errs, &errs
	pipe, err := archive.StdoutPipe()
	if err != nil {
		return err
	}
	untar.Stdin = pipe
	if err := untar.Start(); err != nil {
		return err
	}
	if err := archive.Run(); err != nil {
		_ = untar.Wait()
		return fmt.Errorf("no code for %s in %s: %w\n%s", tag, from, err, errs.String())
	}
	if err := untar.Wait(); err != nil {
		return fmt.Errorf("unpack %s from %s: %w\n%s", tag, from, err, errs.String())
	}
	return nil
}

// tree identifies the committed content, whatever the commit.
func (w *workspace) tree(ctx context.Context) string {
	out, _ := w.cmd(ctx, "rev-parse", "HEAD^{tree}").Output()
	return strings.TrimSpace(string(out))
}

func (w *workspace) write(name, content string) error {
	path := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func (w *workspace) remove(name string) {
	_ = os.Remove(filepath.Join(w.dir, name))
}

// putSpec replaces SPEC/ with the given version's files.
func (w *workspace) putSpec(specs string, v suite.Version) error {
	for _, name := range []string{"openapi.yaml", "CHANGES.md"} {
		b, err := os.ReadFile(filepath.Join(specs, v.String(), name))
		if err != nil {
			return err
		}
		if err := w.write(filepath.Join("SPEC", name), string(b)); err != nil {
			return err
		}
	}
	return nil
}

// specVersions lists specs/<version> folders in order, within [from, to].
func specVersions(specs string, from, to suite.Version) ([]suite.Version, error) {
	entries, err := os.ReadDir(specs)
	if err != nil {
		return nil, err
	}
	var vs []suite.Version
	for _, e := range entries {
		v, err := suite.ParseVersion(e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		if v.Compare(from) >= 0 && v.Compare(to) <= 0 {
			vs = append(vs, v)
		}
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Compare(vs[j]) < 0 })
	return vs, nil
}

// stats counts the tracked files of the committed workspace, their lines
// (text files only) and bytes: the size of what the agent wrote.
func (w *workspace) stats(ctx context.Context) (files, lines, size int64) {
	out, err := w.cmd(ctx, "ls-files", "-z").Output()
	if err != nil {
		return 0, 0, 0
	}
	for _, name := range strings.Split(strings.TrimRight(string(out), "\x00"), "\x00") {
		if name == "" || name == "TASK.md" || name == "REPORT.md" || strings.HasPrefix(name, "SPEC/") {
			continue // ours, not the agent's
		}
		b, err := os.ReadFile(filepath.Join(w.dir, name))
		if err != nil {
			continue
		}
		files++
		size += int64(len(b))
		if !bytes.Contains(b[:min(len(b), 8000)], []byte{0}) {
			lines += int64(bytes.Count(b, []byte{'\n'}))
		}
	}
	return files, lines, size
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}
