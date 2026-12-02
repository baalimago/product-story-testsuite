// Package opencode is OpenCode (opencode.ai), run with opencode run
// --format json.
package opencode

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/harness"
)

//go:embed Dockerfile
var build embed.FS

func init() { harness.Register(openCode{}) }

type openCode struct{}

// provider is OpenCode's provider id for each auth mode: the part before
// the slash in its provider/model ids.
var provider = map[string]string{
	"anthropic": "anthropic",
	"openai":    "openai",
}

func (openCode) Spec() harness.Spec {
	return harness.Spec{
		Name:    "opencode",
		Build:   build,
		Version: []string{"opencode", "--version"},
		Auth: []harness.Auth{
			{Name: "anthropic", Env: "ANTHROPIC_API_KEY", Header: "x-api-key", Upstream: "https://api.anthropic.com", BaseURLEnv: "ANTHROPIC_BASE_URL", BaseURLPath: "/v1"},
			{Name: "openai", Env: "OPENAI_API_KEY", Header: "Authorization", Upstream: "https://api.openai.com", BaseURLEnv: "OPENAI_BASE_URL", BaseURLPath: "/v1"},
		},
		StateDir: "/psts-state",
		Env: map[string]string{
			// Sessions live under $XDG_DATA_HOME/opencode, so --continue
			// finds the last one in the state folder.
			"XDG_DATA_HOME": "/psts-state",
			// Use the model list built into this version instead of
			// fetching models.dev at every start: the same version always
			// sees the same models, and nothing leaves past the meter.
			"OPENCODE_DISABLE_MODELS_FETCH": "1",
			"OPENCODE_DISABLE_AUTOUPDATE":   "1",
		},
	}
}

// Command runs one opencode run. Its config goes in OPENCODE_CONFIG_CONTENT:
// the provider's base URL is the meter (OpenCode substitutes {env:VAR}
// itself, so no shell is needed), every permission is allowed, and
// snapshots are off: they are OpenCode's undo, a git copy of the workspace
// at every step, which costs time and disk the language would be charged
// for.
func (openCode) Command(t harness.Turn) []string {
	prov := provider[t.Auth.Name]
	model := t.Model
	if model != "" && !strings.Contains(model, "/") && prov != "" {
		model = prov + "/" + model
	}
	cfg := map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"autoupdate": false,
		"share":      "disabled",
		"snapshot":   false,
		"permission": map[string]any{"*": "allow"},
	}
	if prov != "" {
		p := map[string]any{"options": map[string]any{"baseURL": "{env:" + t.Auth.BaseURLEnv + "}"}}
		// A model OpenCode doesn't know yet runs only if the config
		// names it; without that, opencode run waits forever.
		if id, ok := strings.CutPrefix(model, prov+"/"); ok {
			p["models"] = map[string]any{id: map[string]any{}}
		}
		cfg["provider"] = map[string]any{prov: p}
	}
	b, _ := json.Marshal(cfg)
	args := []string{"env", "OPENCODE_CONFIG_CONTENT=" + string(b), "opencode", "run", "--format", "json"}
	if model != "" {
		args = append(args, "--model", model)
	}
	if t.Resume {
		args = append(args, "--continue")
	}
	return append(args, "--", t.Prompt)
}

// Parse reads opencode run --format json: one event per part of the
// assistant's messages. A step is one model call; tools are reported once
// they have finished.
func (openCode) Parse(line string) []harness.Event {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "{") {
		return harness.Plain(line)
	}
	var ev struct {
		Type string `json:"type"`
		Part struct {
			Text   string `json:"text"`
			Tool   string `json:"tool"`
			Reason string `json:"reason"`
			State  struct {
				Status   string          `json:"status"`
				Input    json.RawMessage `json:"input"`
				Error    string          `json:"error"`
				Metadata struct {
					Exit *int `json:"exit"`
				} `json:"metadata"`
			} `json:"state"`
		} `json:"part"`
		Error struct {
			Name string `json:"name"`
			Data struct {
				Message string `json:"message"`
			} `json:"data"`
		} `json:"error"`
	}
	if json.Unmarshal([]byte(line), &ev) != nil {
		return nil
	}
	switch ev.Type {
	case "text":
		if strings.TrimSpace(ev.Part.Text) != "" {
			return []harness.Event{{Kind: harness.Say, Text: ev.Part.Text}}
		}
	case "tool_use":
		s := ev.Part.State
		out := []harness.Event{tool(ev.Part.Tool, s.Input)}
		if s.Status == "error" || (s.Metadata.Exit != nil && *s.Metadata.Exit != 0) {
			out = append(out, harness.Event{Kind: harness.ToolError})
		}
		return out
	case "step_finish":
		// "tool-calls" means another step follows. "unknown" is a model
		// call that failed: OpenCode then tries again at once, without end.
		switch ev.Part.Reason {
		case "tool-calls", "unknown":
			return nil
		}
		return []harness.Event{{Kind: harness.Done}}
	case "error":
		msg := ev.Error.Data.Message
		if msg == "" {
			msg = ev.Error.Name
		}
		return []harness.Event{{Kind: harness.Info, Text: "error: " + msg}, {Kind: harness.Done, Failed: true}}
	}
	return nil
}

func tool(name string, raw json.RawMessage) harness.Event {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string {
		s, _ := in[k].(string)
		return s
	}
	e := harness.Event{Kind: harness.Tool, Tool: name}
	path := harness.Workspace(str("filePath"))
	switch name {
	case "read":
		e.Detail = path
	case "write":
		e.Detail = path + fmt.Sprintf("  +%d", harness.Lines(str("content")))
	case "edit":
		e.Detail = path + fmt.Sprintf("  +%d −%d", harness.Lines(str("newString")), harness.Lines(str("oldString")))
	case "multiedit":
		e.Detail = path
	case "apply_patch":
		e.Detail = patchFiles(str("patchText"))
	case "bash":
		e.Shell = str("command")
		e.Detail = e.Shell
	case "grep", "glob":
		e.Detail = str("pattern")
	case "list":
		e.Detail = harness.Workspace(str("path"))
	case "webfetch":
		e.Detail = str("url")
	case "websearch", "codesearch":
		e.Detail = str("query")
	case "task":
		e.Detail = str("description")
	case "todowrite", "todoread":
		e.Tool, e.Detail = "Todo", "updated the plan"
	}
	return e
}

// patchFiles lists what an apply_patch call touches, from its file
// headers: "add store.go, update main.go".
func patchFiles(patch string) string {
	var files []string
	for _, l := range strings.Split(patch, "\n") {
		for _, op := range []string{"Add", "Update", "Delete"} {
			if f, ok := strings.CutPrefix(l, "*** "+op+" File: "); ok {
				files = append(files, strings.ToLower(op)+" "+harness.Workspace(strings.TrimSpace(f)))
			}
		}
	}
	return strings.Join(files, ", ")
}
