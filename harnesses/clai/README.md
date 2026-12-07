# clai

[clai](https://github.com/baalimago/clai), built with `go install` in a Go
build stage (`CLAI_VERSION` build arg, default `main` until
baalimago/clai#194 is released) and copied onto the language image, with
`ripgrep tree jq file rsync` so all of its file tools load. clai is the
harness for running "vanilla" models: psts sets the system prompt, clai
supplies the tools and the agent loop. One turn is

```
clai -json query -qs -ro -prp=/opt/psts/clai-profile.json -t='*' -summarize=false -cm=<model> [-re] -- "<prompt>"
```

```
ANTHROPIC_API_KEY=sk-ant-… psts grade go clai                        # claude-sonnet-5-5
ANTHROPIC_API_KEY=sk-ant-… psts grade go clai -model claude-opus-5-5
OPENAI_API_KEY=sk-…        psts grade go clai -auth openai            # gpt-6-luna
DEEPSEEK_API_KEY=sk-…      psts grade go clai -auth deepseek          # deepseek-flash
```

- **Auth.** `anthropic`, `openai` or `deepseek`, whichever key is set, in
  that order. `-model` has to be that provider's model: clai picks the vendor
  from the model name. Without `-model` it is clai's default for the
  provider.
- **System prompt.** [`profile.json`](profile.json), copied into the image
  and passed with `-prp`: a short, model-neutral "you work alone, decide for
  yourself, build and run what you write" prompt, plus every tool. Edit it
  to change what the models are told.
- **No loop.** A turn is one plain query, which ends when the model stops
  calling tools; anything but `done` in clai's run summary (`-qs`) marks it
  failed.
  `-l` is not used: Sonnet ended every turn with a summary and no
  `complete_task`, so clai restarted the finished work in a fresh session,
  a quarter to a third of all steps.
- **Output.** `-ro` keeps stdout for the replies: one `reply` record per
  step instead of a stream of deltas. Tool calls and results come on stderr,
  which psts merges.
- **Pointing clai at the meter.** clai has no base URL variable. Each model's
  URL is in `<config>/<vendor>_<family>_<model>.json`, written with defaults
  the first time a model is used. So every turn, a `sh -c` wrapper deletes
  the provider's model files, has clai write fresh ones in a run that can't
  reach anything (no key, a proxy that isn't there, stopped as soon as the
  file exists, since DeepSeek's key is optional), and swaps the provider's
  host in them for the meter. Then it prints `{"type":"psts_start","model":…}`,
  since clai's stream doesn't name the model.
- **State.** `CLAI_CONFIG_DIR` and `CLAI_CACHE_DIR` are in the state folder.
  A resumed turn is `-re`, a reply to the previous query, which continues its
  conversation.
- **Kept from clai.** Per-model request settings (Anthropic: temperature
  0.5), no tool-call or token limit. The one exception is Anthropic's
  `max_tokens`: the wrapper raises clai's 8192 to 32000 in the model file,
  since Sonnet's replies writing a whole Rust service were cut off at 8192
  in every iteration of the loop then in use. Conversation titles
  (`-summarize`) are off: they are extra model calls that aren't the agent's
  work.
- **Cost.** Priced from the meter's tokens at list price
  (`internal/pricing/anthropic.json`, `openai.json`, `deepseek.json`), not
  from clai's estimate.

## clai fixes this needs (baalimago/clai#194)

- The DeepSeek vendor ignored the model file's `url` and always called
  api.deepseek.com, so it couldn't go through the meter. Fixed in the PR.
  xai, mistral, gemini, openrouter, berget and inception have the same
  pattern.
- The Anthropic vendor streamed a tool call's input JSON as reply text, so
  the `reply` before a `tool_call` ended in its arguments. Fixed in the PR;
  Parse still cuts them off for released clai.

Still open in clai: text the model writes before a tool call is left out of
the history sent back to it (only the `tool_use` is kept), and an
`ANTHROPIC_BASE_URL`-style variable would turn the wrapper into a plain
command.

`testdata/` is real `clai -json` output from the wrapper (clai v1.14.0 with
#194), against a scripted Anthropic Messages, OpenAI Responses and Chat
Completions server behind psts's meter.
