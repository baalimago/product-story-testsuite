# DeepSeek

[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness) (`dsh`),
DeepSeek's own open-source agent harness (npm `@deepseek-ai/dsh`, developer
preview), run with its headless profile:

```
dsh headless [--patch <model overlay>] --json --permission-mode danger-full-access \
  --approval-policy never [--session-id <newest session>] -- "<prompt>"
```

```
DEEPSEEK_API_KEY=sk-… psts grade go deepseek                         # deepseek-flash
DEEPSEEK_API_KEY=sk-… psts grade go deepseek -model deepseek-v4-pro
```

- **Install.** dsh is a Node package (Node >= 24.9). The image gets its own
  Node in `/opt/dsh/node`, kept off `PATH`, so a Go, Rust or Java agent isn't
  handed a Node toolchain; `/usr/local/bin/dsh` runs dsh with it. Build args
  `DSH_VERSION` (default latest) and `NODE_VERSION`.
- **Provider.** dsh speaks DeepSeek's Anthropic-compatible Messages API
  (`https://api.deepseek.com/anthropic`, key in `x-api-key`) and reads
  `DEEPSEEK_BASE_URL`, so the meter sits in between with no config file.
- **Model.** The headless profile defaults to `deepseek-flash`. `-model` is
  written as a patch overlay on the `agent-default-model` entry; pass it on
  every turn, since a resumed session takes the current default.
- **Permissions.** `DSH_PERMISSION_MODE=danger-full-access` plus the flags:
  no sandbox of its own and no approvals; the container is the sandbox.
- **State.** `DSH_HOME` is the state folder. dsh resumes by session id only,
  so a resumed turn picks the newest session under `$DSH_HOME/sessions`.
- **Telemetry** to DeepSeek's collector is off (`DSH_TELEMETRY_DISABLED=1`).
  dsh also makes a second, small model call per session to title it; the
  meter counts it like any other call.
- **Cost.** dsh prints token counts per step but no cost, so the run is
  priced from the meter's tokens at list price
  (`internal/pricing/deepseek.json`, `cost_source: list-price`). That file
  holds the peak rate; DeepSeek charges half off-peak (most hours, all
  weekend), so list price can be up to twice the bill.
- **Feed.** Assistant text arrives per step, not per token. A shell command
  that exits non-zero counts as a tool error, as with the other harnesses.

`testdata/headless.jsonl` is real `dsh headless --json` output (0.2.2-rc.5)
against a scripted model server, from `Command`'s own script.
