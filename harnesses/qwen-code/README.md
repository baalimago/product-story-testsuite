# Qwen Code

Alibaba's [Qwen Code](https://github.com/QwenLM/qwen-code) CLI, installed
from npm (`QWEN_CODE_VERSION` build arg, default latest) and run as

```
qwen --yolo --output-format stream-json --auth-type openai [--model <model>] [--continue] "<prompt>"
```

```
DASHSCOPE_API_KEY=sk-… psts grade go qwen-code                      # Qwen Code's default, qwen3.7-max
DASHSCOPE_API_KEY=sk-… psts grade go qwen-code -model qwen3-coder-plus
```

- **Provider.** Alibaba Cloud Model Studio, international (Singapore),
  through its OpenAI-compatible Chat Completions endpoint
  (`https://dashscope-intl.aliyuncs.com/compatible-mode/v1`). The key is a
  Model Studio API key. Qwen Code always reads `OPENAI_API_KEY` and
  `OPENAI_BASE_URL`; the first holds a dummy, the second points at the meter.
  Streams ask for `include_usage`, so the meter counts every call.
- **Not supported: Qwen OAuth / subscription.** Its tokens are refreshed by
  Qwen Code itself, which doesn't fit the meter holding the credential.
- **Node.** Qwen Code needs Node 22+. The image gets the latest Node 24 in
  `/opt/qwen-node` (checksum verified), off `PATH`, so agents in the Go,
  Rust or Java images don't see a Node toolchain they weren't given.
- **Settings.** `/etc/qwen-code/settings.json` turns off auto-update, the
  update nag and usage statistics. `QWEN_HOME` is the state folder, so
  `--continue` picks up the last session (`-session`).
- **Cost.** Qwen Code prints token counts but no cost, so the run is priced
  from the meter's tokens at list price (`internal/pricing/qwen.json`,
  lowest input-length tier; `cost_source: list-price`). A model missing
  there gets no cost; add it.
- **Side calls.** Qwen Code makes model calls of its own besides the agent
  loop (one extra in a six-step test turn). They go through the meter and
  count like the rest.

`testdata/` is real `qwen` 0.29.2 output through the meter against a
scripted model server: a turn with file and shell tools, a `--continue`
turn, and a turn whose provider is down.
