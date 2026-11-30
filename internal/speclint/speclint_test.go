package speclint

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSpecs checks every committed spec. It is the spec lint: 'go test'
// fails when a spec is invalid or breaks the suite's conventions.
func TestSpecs(t *testing.T) {
	results, err := Dir(context.Background(), filepath.Join("..", "..", "specs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(results) < 10 {
		t.Fatalf("found %d spec versions, want at least 10", len(results))
	}
	for _, r := range results {
		for _, p := range r.Problems {
			t.Errorf("specs/%s: %s", r.Version, p)
		}
	}
}

// TestCatchesBrokenSpec proves the lint fails on the mistakes it claims to catch.
func TestCatchesBrokenSpec(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "specs", "1.0.0", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(src), "  version: 1.0.0", "  version: 1.0.1", 1)
	broken = strings.Replace(broken, "operationId: getDog\n", "operationId: listDogs\n", 1)
	dir := filepath.Join(t.TempDir(), "1.0.0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "openapi.yaml"), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(File(context.Background(), dir, "1.0.0"), "\n")
	for _, want := range []string{"CHANGES.md is missing", `reuses operationId "listDogs"`, `info.version is "1.0.1"`} {
		if !strings.Contains(got, want) {
			t.Errorf("lint output lacks %q:\n%s", want, got)
		}
	}
}
