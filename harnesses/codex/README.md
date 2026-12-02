# Codex

OpenAI's [Codex CLI](https://github.com/openai/codex), installed from its
static musl release (`CODEX_VERSION` build arg, default latest) and run as

```
codex exec --json --dangerously-bypass-approvals-and-sandbox --skip-git-repo-check \
  -c model_provider=psts ... [-m <model>] [resume --last] "<prompt>"
```

```
OPENAI_API_KEY=sk-… psts grade go codex                 # Codex's default model
OPENAI_API_KEY=sk-… psts grade go codex -model gpt-5.5
```

- **Provider.** Codex's built-in OpenAI provider prefers a WebSocket to the
  Responses API, which the meter can't count, so psts gives it a provider of
  its own (`model_providers.psts`, `wire_api = "responses"`) pointed at the
  meter. Same API, same models, plain HTTP streaming.
- **State.** `CODEX_HOME` is the state folder, so `resume --last` continues
  the last session (`-session`).
- **Cost.** Codex prints token counts but no cost, so the run is priced from
  the meter's tokens at list price (`internal/pricing/openai.json`,
  `cost_source: list-price`). A model missing there gets no cost; add it.
- **Not yet: ChatGPT sign-in.** Codex on a ChatGPT plan talks to a different
  backend with short-lived tokens that Codex refreshes itself, which doesn't
  fit the meter holding the credential. API keys only for now.

`testdata/exec.jsonl` is real `codex exec --json` output (0.173.0) against
a scripted model server.
