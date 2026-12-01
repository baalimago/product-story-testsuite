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
| `auth` | list of `{name, env, header}` ways to authenticate. The real credential is read from `env` on the host and sent by the meter in `header` (`Bearer ` is added for `Authorization`); inside the container `env` holds a dummy. `-auth <name>` picks one; by default the first whose variable is set |
| `env` | extra env vars for the container |
| `state_dir` | where the harness keeps its sessions and memory in the container. psts mounts one folder there for the whole run (`agent-state/` in the results), so every turn sees what earlier turns left. Leave it out for a harness with no state |
| `resume_args` | added from the second turn on, to continue the previous session (`--continue` for Claude Code) |
| `feed` | how to read the harness's output for the live activity feed: `claude-stream-json`, or leave it out for plain lines |

The agent runs as root in a new container every turn, with the workspace
mounted at `/workspace` and its state folder at `state_dir`. The container
is thrown away after the turn; the workspace and the state folder are kept
for the whole run, so the agent continues where it left off. Its model traffic goes through the
meter, which holds the real key and counts tokens.

## Claude Code: API key or subscription

```
ANTHROPIC_API_KEY=sk-ant-… psts grade go claude-code              # API billing
claude setup-token                                                # once, prints a token
CLAUDE_CODE_OAUTH_TOKEN=… psts grade go claude-code -auth subscription
```

Either way the credential stays on the host; the agent sees a dummy and talks
to the meter. Tokens are counted from the responses in both modes. A
subscription has usage windows, so a long run can stall on them.
