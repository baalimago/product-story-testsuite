package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd"

	"github.com/baalimago/product-story-testsuite/internal/app"
)

func TestManPageListsEveryCommand(t *testing.T) {
	var out bytes.Buffer
	commands := Commands("psts")
	page, err := cmd.RenderManPage(cmd.ManPage{Name: "psts", Summary: "s"}, commands)
	if err != nil {
		t.Fatal(err)
	}
	out.Write(page)
	for _, want := range []string{`.SS "grade|g"`, `.SS "report|r"`, `.SS "version|v"`, `.SS "man"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("man page lacks %s", want)
		}
	}
}

func TestGradeNeedsLanguageAndHarness(t *testing.T) {
	status, err := cmd.RunSilent(context.Background(), []string{"psts", "grade", "go"}, Commands("psts"))
	if status != 1 || err == nil || !strings.Contains(err.Error(), "psts grade <language> <harness>") {
		t.Fatalf("got status %d, err %v; want 1 and a usage error", status, err)
	}
}

func TestManVersion(t *testing.T) {
	for version, want := range map[string]string{"0.1.0-dev": "", "1.2.3": "v1.2.3", "v1.2.3": "v1.2.3"} {
		old := app.Version
		app.Version = version
		if got := manVersion(); got != want {
			t.Errorf("manVersion() for %q = %q, want %q", version, got, want)
		}
		app.Version = old
	}
}
