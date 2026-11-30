# Harnesses

A harness is the agent under test. Each folder holds:

- `Dockerfile`: starts `ARG BASE` / `FROM ${BASE}` (the language image,
  `psts-lang-<language>`) and installs the harness. The result is tagged
  `psts-<language>-<harness>`.
- `harness.json`:

| Key | Meaning |
|-----|---------|
| `command` | argv that runs one prompt to completion, non-interactively. `{prompt}` is replaced with the prompt text, `{model}` with `-model` |
| `model_args` | appended to `command` only when `-model` is given |
| `version_command` | argv printing the harness version, recorded in `run.json` |
| `upstream` | the real provider, e.g. `https://api.anthropic.com` |
| `base_url_env` | env var the harness reads its API base URL from; set to the meter |
| `api_key_env` | env var holding the API key: read from the host for the meter, set to a dummy inside the container |
| `key_header` | how the provider wants the key: `x-api-key` or `Authorization` (Bearer) |
| `env` | extra env vars for the container |

The agent runs in its own container as the host user, with `HOME=/tmp/home`
and the workspace mounted at `/workspace`. Its model traffic goes through the
meter, which holds the real key and counts tokens.
