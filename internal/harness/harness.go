// Package harness loads an agent harness folder (harnesses/<name>).
package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config is harness.json.
type Config struct {
	Command        []string          `json:"command"`
	ModelArgs      []string          `json:"model_args"`
	VersionCommand []string          `json:"version_command"`
	Upstream       string            `json:"upstream"`
	BaseURLEnv     string            `json:"base_url_env"`
	Auth           []Auth            `json:"auth"`
	Env            map[string]string `json:"env"`
	// Feed is how to read the harness's output for the live activity feed:
	// "claude-stream-json", or "" for plain lines.
	Feed string `json:"feed"`
	// StateDir is where the harness keeps its sessions and memory inside
	// the container. psts mounts one folder there for the whole run, so
	// state carries over from turn to turn.
	StateDir string `json:"state_dir"`
	// ResumeArgs are added from the second turn on, to continue the
	// session instead of starting a new one.
	ResumeArgs []string `json:"resume_args"`
}

// Auth is one way to authenticate to the upstream. The real credential is
// read from Env on the host and sent by the meter in Header ("Bearer " is
// added for Authorization); inside the container Env holds a dummy.
type Auth struct {
	Name   string `json:"name"`
	Env    string `json:"env"`
	Header string `json:"header"`
}

// Harness is a loaded harness folder.
type Harness struct {
	Name string
	Dir  string
	Config
}

// Load reads harnesses/<name>.
func Load(root, name string) (Harness, error) {
	dir := filepath.Join(root, name)
	b, err := os.ReadFile(filepath.Join(dir, "harness.json"))
	if err != nil {
		return Harness{}, fmt.Errorf("harness %q: %w", name, err)
	}
	h := Harness{Name: name, Dir: dir}
	if err := json.Unmarshal(b, &h.Config); err != nil {
		return Harness{}, fmt.Errorf("harness %q: harness.json: %w", name, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Dockerfile")); err != nil {
		return Harness{}, fmt.Errorf("harness %q: no Dockerfile", name)
	}
	switch {
	case len(h.Command) == 0:
		return Harness{}, fmt.Errorf("harness %q: harness.json has no command", name)
	case h.Upstream == "" || h.BaseURLEnv == "" || len(h.Auth) == 0:
		return Harness{}, fmt.Errorf("harness %q: harness.json needs upstream, base_url_env and auth", name)
	}
	if _, ok := feeds[h.Feed]; !ok {
		return Harness{}, fmt.Errorf("harness %q: unknown feed %q", name, h.Feed)
	}
	for _, a := range h.Auth {
		if a.Name == "" || a.Env == "" || a.Header == "" {
			return Harness{}, fmt.Errorf("harness %q: every auth entry needs name, env and header", name)
		}
	}
	return h, nil
}

// Image is the tag of the language+harness image.
func (h Harness) Image(language string) string { return "psts-" + language + "-" + h.Name }

// BuildImage builds the harness layer on the language image.
func (h Harness) BuildImage(ctx context.Context, language, base string) error {
	cmd := exec.CommandContext(ctx, "docker", "build", "-q", "--build-arg", "BASE="+base, "-t", h.Image(language), h.Dir)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("build image %s: %w\n%s", h.Image(language), err, out)
	}
	return nil
}

// Argv is the command for one prompt. resume continues the previous
// session, for every turn after the first.
func (h Harness) Argv(prompt, model string, resume bool) []string {
	args := subst(h.Command, prompt, model)
	if model != "" {
		args = append(args, subst(h.ModelArgs, prompt, model)...)
	}
	if resume {
		args = append(args, h.ResumeArgs...)
	}
	return args
}

func subst(in []string, prompt, model string) []string {
	r := strings.NewReplacer("{prompt}", prompt, "{model}", model)
	out := make([]string, len(in))
	for i, a := range in {
		out[i] = r.Replace(a)
	}
	return out
}

// PickAuth returns the auth mode called name and its credential from the
// host environment. With an empty name, it is the first mode whose variable
// is set, so a run uses whatever credential the host has.
func (h Harness) PickAuth(name string) (Auth, string, error) {
	var names []string
	for _, a := range h.Auth {
		names = append(names, a.Name+" ("+a.Env+")")
		if name != "" && a.Name != name {
			continue
		}
		if v := os.Getenv(a.Env); v != "" {
			return a, v, nil
		}
		if name != "" {
			return Auth{}, "", fmt.Errorf("-auth %s needs %s set on the host", name, a.Env)
		}
	}
	if name != "" {
		return Auth{}, "", fmt.Errorf("harness %s has no auth mode %q; it has %s", h.Name, name, strings.Join(names, ", "))
	}
	return Auth{}, "", fmt.Errorf("no credential for harness %s: set one of %s", h.Name, strings.Join(names, ", "))
}
