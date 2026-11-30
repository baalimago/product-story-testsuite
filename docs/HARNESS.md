# Harness

`psts grade <language> <harness>` takes one agent harness through the whole
product story in one language. It borrows the measurement approach from
beachboxbench (`bbb`): one cgroup per thing measured, an adapter per agent
harness, provenance for every number.

```
ANTHROPIC_API_KEY=... psts grade go claude-code -max-tokens 5000000
CLAUDE_CODE_OAUTH_TOKEN=... psts grade go claude-code -auth subscription   # token from claude setup-token
```

## What one run is

```
build images      psts-lang-<language>, then psts-<language>-<harness> on top
start the meter   model proxy on the Docker bridge, holding the real key
for version in -from .. -to:
    inject   SPEC/openapi.yaml, SPEC/CHANGES.md, TASK.md      -> commit
    agent    harness runs TASK.md as its prompt, in its own container -> commit
    build    ./build.sh in a fresh language container
    start    ./start.sh with fixed limits, wait for GET /health
    test     hidden tests over HTTP; report to reports/<v>-r<round>.md
    while tests fail and rounds are left:
        REPORT.md + the fix prompt -> agent -> build -> start -> test
write run.json and the summary
```

Every version starts from the previous version's workspace, so the agent
always adapts its own earlier code. A version that still fails after its
fix rounds does not stop the run: the next version starts from it, and
each version is scored separately.

The default range is the first spec up to the newest version that has tests
(versions after it would be graded by nothing new).

## Output

What each file holds, field by field, and how to chart runs against each
other: [`docs/RESULTS.md`](RESULTS.md).

The terminal shows one live line, redrawn in place, and one line per finished
phase:

```
✓ 1.0.0  agent       4m02s  812k tok  cpu 1m20s  peak 620Mi
✓ 1.0.0  build         13s  cpu 36s  peak 377Mi
✓ 1.0.0  start        0.2s  healthy
✗ 1.0.0  test         0.4s  61/74 passed, 5 problems  cpu 0.3s  peak 9Mi
⠹ 1.0.0  fix 1/3     1m12s of 7m40s │ 1.1M tok (40k in · 90k out · 960k cache) 22% │ cpu 31s · mem 410Mi/620Mi
```

The live line has the version and phase, the phase's time and the run's,
tokens for the whole run (and the share of `-max-tokens`), and CPU and
memory (now/peak) of the container running now. Without a terminal only
the finished lines are printed.

Results go to `results/<language>-<harness>-<time>/` (`-out`):

| File | What |
|------|------|
| `run.json` | provenance (psts version, prompt version, image digests, harness version, model, limits) and per-version results |
| `steps.jsonl` | one row per phase (agent, build, start, test) of every round: tokens, wall time, CPU, memory, workspace size, test results |
| `model-calls.jsonl` | one line per model call: path, status, tokens, time. No content. |
| `reports/<v>-r<round>.md`, `.json` | every test report the agent got, and the full summary |
| `logs/<v>-r<round>-agent.log` | the harness's output |
| `workspace/` | the agent's git repo, one commit per step |

## Prompts

What the agent is told lives in `prompts/v<N>/` (`task.md`, `fix.md`), as
templates. Released versions are never edited: a change is a new `v<N+1>`,
and `run.json` records which one a run used. See `prompts/README.md`.

## Languages and harnesses

```
languages/<name>/Dockerfile     toolchain image, tagged psts-lang-<name>;
                                LABEL psts.language="Go 1.27" names it in the task
harnesses/<name>/Dockerfile     FROM the language image, adds the harness
harnesses/<name>/harness.json   how to run it; see harnesses/README.md
```

A language is only an environment: the toolchain image the agent works in
and the service is built and run on. The task says which language to write
in and nothing else; libraries, frameworks and tools are the agent's choice.

A harness is usable if it can run a prompt to completion non-interactively,
use a shell, and take its model base URL from an environment variable.

## Keeping the agent from peeking

| Leak | Mitigation |
| --- | --- |
| The suite (tests, future specs) | Only `workspace/` is mounted into the agent's container. |
| Other runs | One workspace per run; nothing is shared between containers. |
| The grader | Grading runs in separate containers after the agent has stopped, on a copy of the workspace without `.git`. |
| Credentials | The agent gets a dummy. The real API key or subscription token (`-auth`) is read from the host environment by the meter only. |
| The internet | Not yet restricted: the agent container has normal egress (it needs package registries). An allowlisting egress proxy is open work. |

## Measuring

**Tokens.** All model traffic goes through the meter, which listens on the
Docker bridge gateway (never on all interfaces). It forwards to the
harness's `upstream` with the real key and counts every `usage` object in
responses, streamed or not, which covers Anthropic's and OpenAI's APIs.

**Stop-loss.** With `-max-tokens`, the meter answers `429` once the budget
is spent, the agent's container is killed, and the run ends with
`"stopped": "token budget spent"` in `run.json`. Tokens are counted as
responses arrive, so a run overshoots by at most the calls in flight.

**CPU and memory.** Every container gets its own cgroup; a sampler reads it
every second: CPU time, memory now, peak memory, and memory-time (GiB·s).
cgroup v2 (systemd or cgroupfs driver) and v1 are supported.

**Limits.** The agent: `-agent-cpus 4 -agent-memory 4g -agent-timeout 1h`.
The graded service: `-cpus 2 -memory 1g`. Containers run as root, so the agent
and `build.sh` can install anything; psts hands the files back to the host
user afterwards.

## Open

- Load benchmarks at checkpoint versions (vegeta), see `docs/ROADMAP.md`.
- Egress allowlist for the agent container.
- Disk use: workspace size and the agent container's writable layer.
- `runsc` (gVisor) as an option for a stronger boundary.
- Reporting rounds-to-green and tokens per version across runs.
