package harnesses

import (
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

// Every registered harness has what psts needs to run it.
func TestRegistered(t *testing.T) {
	names := harness.Names()
	if len(names) == 0 {
		t.Fatal("no harnesses registered")
	}
	for _, n := range names {
		if _, err := harness.Get(n); err != nil {
			t.Error(err)
		}
	}
}
