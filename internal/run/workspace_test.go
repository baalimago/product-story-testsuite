package run

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// The agent's workspace holds no repository of ours: the record lives
// beside it, and a run can be restored from that record.
func TestWorkspaceKeepsItsHistoryOutside(t *testing.T) {
	ctx := context.Background()
	out := t.TempDir()
	w, err := newWorkspace(ctx, filepath.Join(out, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.write("main.go", "package main\n"); err != nil {
		t.Fatal(err)
	}
	// A repository the agent made itself is left alone and not recorded.
	if err := w.write(".git/HEAD", "ref: refs/heads/agent\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.commit(ctx, "agent: 1.0.0 round 0"); err != nil {
		t.Fatal(err)
	}
	if err := w.git(ctx, "tag", "-f", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if !isDir(filepath.Join(out, HistoryDir)) {
		t.Fatalf("no %s beside the workspace", HistoryDir)
	}
	if b, _ := os.ReadFile(filepath.Join(w.dir, ".git", "HEAD")); string(b) != "ref: refs/heads/agent\n" {
		t.Fatalf("the agent's own .git was touched: %q", b)
	}
	if files, lines, _ := w.stats(ctx); files != 1 || lines != 1 {
		t.Fatalf("stats = %d files, %d lines, want 1 and 1", files, lines)
	}
	if w.tree(ctx) == "" {
		t.Fatal("no tree for the committed workspace")
	}

	again, err := newWorkspace(ctx, filepath.Join(t.TempDir(), "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if err := again.restore(ctx, w.dir, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(again.dir, "main.go")); string(b) != "package main\n" {
		t.Fatalf("restored main.go = %q", b)
	}
	if _, err := os.Stat(filepath.Join(again.dir, ".git")); err == nil {
		t.Fatal("the restored workspace has a .git")
	}
}

func TestSnapshotBefore(t *testing.T) {
	specs, db := t.TempDir(), t.TempDir()
	for _, v := range []string{"1.0.0", "1.1.0", "2.0.0"} {
		os.MkdirAll(filepath.Join(specs, v), 0o755)
	}
	for _, f := range []string{"1.1.0-r0.tar.gz", "1.1.0-r2.tar.gz", "1.1.0-r1.tar.gz", "1.0.0-r0.tar.gz", "1.1.0-r0.sql"} {
		os.WriteFile(filepath.Join(db, f), nil, 0o644)
	}
	if got := snapshotBefore(specs, db, suite.MustVersion("2.0.0")); filepath.Base(got) != "1.1.0-r2.tar.gz" {
		t.Errorf("before 2.0.0: %q, want the last round of 1.1.0", got)
	}
	if got := snapshotBefore(specs, db, suite.MustVersion("1.0.0")); got != "" {
		t.Errorf("before the first version: %q, want none", got)
	}
	if got := snapshotBefore(specs, t.TempDir(), suite.MustVersion("2.0.0")); got != "" {
		t.Errorf("no snapshots kept: %q, want none", got)
	}
}
