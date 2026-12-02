# Kimi

Moonshot AI's [Kimi Code CLI](https://github.com/MoonshotAI/kimi-code)
(`@moonshot-ai/kimi-code` on npm, binary `kimi`). It replaced the Python
`kimi-cli`, which is no longer maintained. Installed with npm on a Node of
its own in `/opt/kimi` (`NODE_VERSION`, `KIMI_CODE_VERSION` build args), so
the language image's toolchain is left alone, and run as

```
KIMI_MODEL_NAME=<model> KIMI_MODEL_API_KEY=… KIMI_MODEL_BASE_URL=<meter>/v1 \
  kimi --output-format stream-json [-C] -p "<prompt>"
```

```
MOONSHOT_API_KEY=sk-… psts grade go kimi                     # kimi-k3.1-pro
MOONSHOT_API_KEY=sk-… psts grade go kimi -model kimi-k2.7-code
```

- **Provider.** No config file and no sign-in: the `KIMI_MODEL_*` variables
  define the provider (type `kimi`, Moonshot's Chat Completions API at
  `api.moonshot.ai/v1`) and the model. Kimi Code has no default model
  without a sign-in, so psts uses `kimi-k3.1-pro` (`DefaultModel`).
- **Autonomy.** `-p` (print mode) always runs in Kimi's `auto` permission
  mode: nothing asks. `--yolo` and `--auto` are refused with `-p`.
- **State.** `KIMI_CODE_HOME` is the state folder (config, sessions, logs),
  so `-C` continues the last session in `/workspace` (`-session`).
  Telemetry is off (`KIMI_DISABLE_TELEMETRY`).
- **Context.** An env-defined model gets Kimi's default 256K context window
  (`KIMI_MODEL_MAX_CONTEXT_SIZE`), so long sessions compact there even on
  the 1M-context K3 models.
- **Cost.** Kimi prints no tokens or cost, so the run is priced from the
  meter's tokens at list price (`internal/pricing/moonshot.json`,
  `cost_source: list-price`). Moonshot reports cache hits as a top-level
  `usage.cached_tokens`, which the meter counts as cache reads.
  `kimi-k2.7-code-highspeed` has no published price of its own; it is
  priced as `kimi-k2.7-code` (longest prefix).
- **Tool errors.** The stream drops each result's error flag, so a tool
  error is read from the text: a shell command's non-zero exit or timeout,
  and an Edit whose `old_string` isn't found. Other failed tools aren't
  counted.
- **Not yet: Kimi Code sign-in** (the subscription's OAuth). API keys only.

`testdata/` is real `kimi -p --output-format stream-json` output (2.8.1)
against scripted model servers.
