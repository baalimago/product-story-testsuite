# pi

[pi](https://github.com/badlogic/pi-mono/tree/main/packages/coding-agent),
Mario Zechner's minimal coding agent (npm `@mariozechner/pi-coding-agent`):
four tools (read, bash, edit, write), no approvals, no sandbox, no
sub-agents. Installed from npm (`PI_VERSION` build arg, default latest) with
a Node of its own under `/opt/pi`, and run as

```
pi --mode json -p [--provider <p> --model <model>] [--continue] "<prompt>"
```

```
ANTHROPIC_API_KEY=sk-ant-… psts grade go pi                          # pi's default Claude model
ANTHROPIC_API_KEY=sk-ant-… psts grade go pi -model claude-opus-5-5
OPENAI_API_KEY=sk-…        psts grade go pi -auth openai -model gpt-5.5
DEEPSEEK_API_KEY=sk-…      psts grade go pi -auth deepseek
```

- **Providers.** pi talks to many providers; psts has the three the meter
  can count and price: `anthropic` (Messages), `openai` (Responses) and
  `deepseek` (Chat Completions). pi has no base URL variable, so each turn
  writes `models.json` in the state folder to point that provider at the
  meter. Without `-model`, pi picks its own default for the provider (only
  one provider has a key in the container).
- **Models pi doesn't know.** pi's model table comes with each release. A
  newer id (e.g. `claude-opus-5-5` on pi 0.73) still works: pi warns, and
  copies the settings of its default model for that provider (context
  window, max output, thinking style). Check the warning in the feed when a
  run looks off.
- **Cost.** pi prints a cost per message, but prices an unknown model at its
  default model's rates, so psts ignores it and prices the meter's tokens
  at list price (`internal/pricing/`, `cost_source: list-price`). DeepSeek
  runs get no cost until `deepseek.json` exists there.
- **Log size.** In json mode pi streams every token as a `message_update`
  line holding the whole message so far, so a long write would log
  megabytes. The command drops `message_update` and `tool_execution_update`
  lines; `message_end` and `tool_execution_end` carry the complete result.
- **State.** `PI_CODING_AGENT_DIR` is the state folder (settings,
  `models.json`, `sessions/`), so `--continue` resumes the last session in
  `/workspace` (`-session`).
- **Toolchain.** pi's Node is not on the agent's PATH, so a Go, Rust or Java
  agent gets exactly the language image's tools.
- **Not yet: subscriptions.** pi can sign in to Claude and ChatGPT plans
  with OAuth, which refreshes its own tokens and doesn't fit the meter
  holding the credential. API keys only.

`testdata/` is real pi 0.73.1 output from this command against scripted
model servers behind the meter (Anthropic and OpenAI).
