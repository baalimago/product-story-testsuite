package grade

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFlagsAfterPositionals(t *testing.T) {
	c := Command()
	out := t.TempDir()
	if err := c.Flagset().Parse([]string{"-rounds", "1", "go", "claude-code", "-max-tokens", "500", "-out", out}); err != nil {
		t.Fatal(err)
	}
	if err := c.Setup(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := c.cfg
	if got.Language != "go" || got.Harness != "claude-code" || got.MaxTokens != 500 || got.Rounds != 1 || got.Out != out {
		t.Fatalf("parsed %+v", got)
	}
	if got.Root.Specs != filepath.Join(".", "specs") {
		t.Fatalf("specs at %q", got.Root.Specs)
	}
}

func TestTooManyPositionals(t *testing.T) {
	c := Command()
	_ = c.Flagset().Parse([]string{"go", "claude-code", "extra"})
	if err := c.Setup(context.Background()); err == nil {
		t.Fatal("three positionals accepted")
	}
}
