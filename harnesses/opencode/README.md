# OpenCode

[OpenCode](https://opencode.ai), installed as the standalone binary from
npm's `opencode-linux-<arch>` package (`OPENCODE_VERSION` build arg, default
latest; no Node needed) and run as

```
env OPENCODE_CONFIG_CONTENT='{…}' opencode run --format json [--model <provider>/<model>] [--continue] -- "<prompt>"
```

```
ANTHROPIC_API_KEY=sk-ant-… psts grade go opencode -model claude-opus-5-5
OPENAI_API_KEY=sk-…        psts grade go opencode -model gpt-5.5
psts grade go opencode -auth openai -model gpt-5.5          # both keys set
```

- **Providers.** `-auth anthropic` (picked first when both keys are set) or
  `-auth openai`. `-model` takes a bare id (`claude-opus-5-5`, prefixed with
  the auth's provider) or a full `provider/model`.
- **Pass `-model`.** Without it OpenCode picks its own default, which in
  1.19.6 is `claude-sonnet-4-6` for Anthropic and `gpt-5.6-terra` for OpenAI.
  It also uses a small model for session titles (`claude-haiku-5-5`,
  `gpt-5.4-nano`); those calls go through the meter and are counted.
- **Config.** Written per turn into `OPENCODE_CONFIG_CONTENT`: the provider's
  `baseURL` is `{env:ANTHROPIC_BASE_URL}` / `{env:OPENAI_BASE_URL}` (the meter;
  OpenCode substitutes it itself), every permission is `allow`, sharing and
  autoupdate are off, and the model is declared under the provider so a
  model newer than OpenCode's built-in list still runs (an undeclared unknown
  model makes `opencode run` hang without output).
- **Snapshots off.** OpenCode's undo keeps a git copy of the workspace at
  every step. That is time and disk the language would be charged for, so
  `snapshot: false`.
- **No models.dev fetch.** `OPENCODE_DISABLE_MODELS_FETCH=1`: the model list
  built into the version is used, so a version always sees the same models
  and nothing but model calls leaves the container.
- **State.** `XDG_DATA_HOME` is the state folder; sessions live in
  `opencode/opencode.db` there, so `--continue` resumes the last one.
- **Cost.** OpenCode prints a cost per step (from its own price list) but no
  total, so the run is priced from the meter's tokens at list price
  (`internal/pricing/anthropic.json`, `openai.json`).
- **ripgrep.** The image gets `ripgrep` from apt when the language image
  lacks it; OpenCode's grep and glob tools would otherwise download it at
  first use. The agent can also run `rg` from its shell.
- **Known issue: a refused call loops.** When the provider answers 401 or
  429 (a bad key, a rate limit), OpenCode 1.19.6 ends the step with reason
  `unknown` and starts the next one at once, without end, printing only
  empty steps. The turn then lasts until `-agent-timeout` (default 1h).
  Parse shows nothing for those steps. A spent `-max-tokens` is not affected:
  psts cancels the run and stops the container as soon as the meter sees it.

`testdata/` is real `opencode run --format json` output (1.19.6), from the
argv `Command` builds, against scripted Anthropic Messages and OpenAI
Responses servers. Workspace paths are rewritten to `/workspace`.
