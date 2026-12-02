# Gemini CLI

Google's [Gemini CLI](https://github.com/google-gemini/gemini-cli), installed
from npm (`GEMINI_CLI_VERSION` build arg, default latest; Node 22 from
nodejs.org on images without Node 20+) and run as

```
gemini -p "<prompt>" --output-format stream-json --yolo --skip-trust [-m <model>] [--resume latest]
```

```
GEMINI_API_KEY=… psts grade go gemini                          # Gemini CLI's default model
GEMINI_API_KEY=… psts grade go gemini -model gemini-3.5-flash
```

- **Provider.** Gemini API with an API key; the meter sits at
  `GOOGLE_GEMINI_BASE_URL` and sends the key upstream as `x-goog-api-key`.
  It counts Gemini's `usageMetadata` (cached tokens inside the prompt count,
  thinking as output). Google sign-in and Vertex AI aren't supported.
- **Settings.** Headless mode needs an auth type in settings, so the first
  turn writes `.gemini/settings.json` in the state folder: API-key auth,
  folder trust, auto-update and usage statistics off. Later turns leave it
  alone.
- **State.** `GEMINI_CLI_HOME` is the state folder; `--resume latest`
  continues the last session (`-session`).
- **Cost.** Gemini CLI reports tokens per model but no cost, so runs are
  priced at list price (`internal/pricing/google.json`, prompts up to 200k
  tokens).
- **Feed.** Assistant text streams in fragments, so the live feed shows
  tool calls and the result, not what the agent says.

`testdata/stream.jsonl` is real Gemini CLI 0.72.0 output against a scripted
model server.
