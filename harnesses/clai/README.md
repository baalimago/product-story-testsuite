# clai

[clai](https://github.com/baalimago/clai), built with `go install` in a Go
build stage (`CLAI_VERSION` build arg, default latest) and copied onto the
language image, with `ripgrep tree jq file rsync` so all of its file tools
load. One turn is

```
clai -json query -t='*' -summarize=false -qs -cm=<model> [-re] -- "<prompt>"
```

```
ANTHROPIC_API_KEY=sk-ant-… psts grade go clai                         # claude-sonnet-5-5
ANTHROPIC_API_KEY=sk-ant-… psts grade go clai -model claude-opus-5-5
OPENAI_API_KEY=sk-…        psts grade go clai -auth openai             # gpt-6-luna
```

- **Auth.** `anthropic` (`ANTHROPIC_API_KEY`) or `openai`
  (`OPENAI_API_KEY`), whichever is set, Anthropic first. `-model` has to be
  that provider's model: clai picks the vendor from the model name. Without
  `-model` it is clai's default for the provider.
- **Pointing clai at the meter.** clai has no base URL variable. Each model's
  URL is in `<config>/<vendor>_<family>_<model>.json`, written with defaults
  the first time a model is used. So every turn, a `sh -c` wrapper deletes
  the provider's model files, has clai write fresh ones in a run without the
  API key (it stops before any request), and swaps the provider's host in
  them for the meter. Then it prints `{"type":"psts_start","model":…}`, since
  clai's stream doesn't name the model.
- **Tools.** `-t='*'`: every built-in tool (`cmd`, `write_file`,
  `apply_patch`, `sed`, `rg`, `go`, `async_cmd`, …). The `cmd`, `go` and
  `async_cmd` calls are the shell commands in `psts report`.
- **State.** `CLAI_CONFIG_DIR` and `CLAI_CACHE_DIR` are in the state folder.
  A resumed turn is `-re`, a reply to the previous query, which continues its
  conversation.
- **Defaults kept.** clai's own system prompt ("You are an assistant for a
  CLI tool. Answer concisely…"), its per-model request settings (Anthropic:
  `max_tokens` 8192, temperature 0.5) and no tool-call or token limit.
  Conversation titles (`-summarize`) are off: they are extra model calls
  that aren't the agent's work.
- **Cost.** The run summary (`-qs`) ends the turn. Its cost estimate isn't
  used: the run is priced from the meter's tokens at list price
  (`internal/pricing/anthropic.json`, `openai.json`).

## Quirks (clai v1.14.0)

- The Anthropic vendor streams a tool call's input JSON as reply text, so
  under `-json` the `reply` before a `tool_call` ends in the call's
  arguments. Parse cuts them off. The conversation sent back to the model is
  right.
- Text the model writes before a tool call is left out of the conversation
  history sent back on later steps: only the `tool_use` is kept.
- A clai with `ANTHROPIC_BASE_URL`/`OPENAI_BASE_URL` (or a `url` override
  flag) would make the wrapper a plain command.
- Not supported yet: DeepSeek through clai. Its key is optional, so the
  keyless run that writes the model file would call the real API. The
  Anthropic subscription token is also left out: it only works for Claude
  Code.

`testdata/` is real `clai -json` output from the wrapper, against a
scripted Anthropic Messages and OpenAI Responses server behind psts's meter.
