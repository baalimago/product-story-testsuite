package run

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/template"
)

// Prompts is one version of prompts/v<N>.
type Prompts struct {
	Version string // "v1"
	task    *template.Template
	fix     *template.Template
}

// PromptData fills the templates; see prompts/README.md.
type PromptData struct {
	Version         string
	PreviousVersion string
	First           bool
	Language        string
	Round, Rounds   int
	Database        bool // the service keeps its data in the provided Postgres
}

// LoadPrompts reads prompts/<version>; an empty version picks the highest.
func LoadPrompts(root, version string) (Prompts, error) {
	if version == "" {
		var err error
		if version, err = latestPrompt(root); err != nil {
			return Prompts{}, err
		}
	}
	p := Prompts{Version: version}
	for name, dst := range map[string]**template.Template{"task.md": &p.task, "fix.md": &p.fix} {
		b, err := os.ReadFile(filepath.Join(root, version, name))
		if err != nil {
			return Prompts{}, fmt.Errorf("prompt %s: %w", version, err)
		}
		t, err := template.New(name).Option("missingkey=error").Parse(string(b))
		if err != nil {
			return Prompts{}, fmt.Errorf("prompt %s/%s: %w", version, name, err)
		}
		*dst = t
	}
	return p, nil
}

// Task renders task.md.
func (p Prompts) Task(d PromptData) (string, error) { return render(p.task, d) }

// Fix renders fix.md.
func (p Prompts) Fix(d PromptData) (string, error) { return render(p.fix, d) }

func render(t *template.Template, d PromptData) (string, error) {
	var b bytes.Buffer
	if err := t.Execute(&b, d); err != nil {
		return "", err
	}
	return strings.TrimSpace(b.String()) + "\n", nil
}

func latestPrompt(root string) (string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", fmt.Errorf("prompts: %w", err)
	}
	var ns []int
	for _, e := range entries {
		if n, err := strconv.Atoi(strings.TrimPrefix(e.Name(), "v")); e.IsDir() && err == nil && strings.HasPrefix(e.Name(), "v") {
			ns = append(ns, n)
		}
	}
	if len(ns) == 0 {
		return "", fmt.Errorf("no prompts/v<N> in %s", root)
	}
	sort.Ints(ns)
	return fmt.Sprintf("v%d", ns[len(ns)-1]), nil
}
