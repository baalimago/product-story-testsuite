package run

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// workspace is the agent's git repository. Every step is committed, so the
// history shows what the agent did for each version and round.
type workspace struct{ dir string }

func newWorkspace(ctx context.Context, dir string) (*workspace, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	w := &workspace{dir: dir}
	if err := w.git(ctx, "init", "-q", "-b", "main"); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *workspace) git(ctx context.Context, args ...string) error {
	args = append([]string{"-c", "user.name=psts", "-c", "user.email=psts@localhost", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = w.dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args[6:], " "), err, out)
	}
	return nil
}

// commit records everything in the workspace; nothing to commit is fine.
func (w *workspace) commit(ctx context.Context, msg string) error {
	if err := w.git(ctx, "add", "-A"); err != nil {
		return err
	}
	return w.git(ctx, "commit", "-q", "--allow-empty", "-m", msg)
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
