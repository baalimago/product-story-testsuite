package run

import (
	"strings"
	"testing"
)

func TestPromptsRender(t *testing.T) {
	p, err := LoadPrompts("../../prompts", "")
	if err != nil {
		t.Fatal(err)
	}
	first, err := p.Task(PromptData{Version: "1.0.0", First: true, Language: "go", LanguagePrompt: "Use Go."})
	if err != nil {
		t.Fatal(err)
	}
	update, err := p.Task(PromptData{Version: "1.1.0", PreviousVersion: "1.0.0", Language: "go", LanguagePrompt: "Use Go."})
	if err != nil {
		t.Fatal(err)
	}
	fix, err := p.Fix(PromptData{Version: "1.1.0", Round: 2, Rounds: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, text, want string }{
		{"first", first, "implement the Kennel API 1.0.0"},
		{"first", first, "Use Go."},
		{"update", update, "implements version 1.0.0"},
		{"fix", fix, "round 2 of 3"},
		{"fix", fix, "REPORT.md"},
	} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%s prompt lacks %q:\n%s", c.name, c.want, c.text)
		}
	}
	if strings.Contains(first, "<no value>") || strings.Contains(update, "<no value>") {
		t.Error("a template field rendered as <no value>")
	}
}
