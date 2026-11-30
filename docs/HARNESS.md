# Harness design (draft)

Status: proposal for discussion. Borrows the measurement approach from
beachboxbench (`bbb`): one cgroup per thing measured, an adapter per agent
harness, provenance for every number.

## What one run is

A **run** is one `(agent harness, model, language, seed)` taken through all
ten spec versions in order. A **step** is one version within a run.

```
for version in 1.0.0 .. 3.0.0:
    inject   spec + changelog + prompt into the workspace
    develop  agent works in a sandbox until it says it's done (or times out)
    grade    build + start the implementation, run hidden tests over HTTP
    bench    at checkpoint versions, k6 load test with fixed limits
    (feedback rounds, if enabled: see decision D1)
    record   tokens, wall time, CPU, memory, disk, test + bench results
    snapshot workspace (git commit) -> next step starts from it
```

Every step starts from the previous step's committed workspace, so the
agent always adapts its own earlier code, never a clean slate.

## Three planes (same split as bbb)

```
 control plane            measurement plane            subject plane
 (psts orchestrator)      (meter proxy, cgroup         (agent sandbox,
                           sampler, test runner, k6)    implementation)
```

- **Control plane**: the orchestrator. Never runs inside a sandbox, never
  mounted into one. Holds specs, tests, benchmarks and results.
- **Measurement plane**: things that observe the subject from outside: an
  LLM metering proxy, the cgroup sampler, the hidden test runner and k6.
- **Subject plane**: the agent's sandbox during *develop*, and the
  implementation's container during *grade*/*bench*. These are two separate
  sandboxes, measured separately.

## Injecting a spec

The workspace is a directory on the host (never tmpfs, same rule as bbb),
a git repo the orchestrator owns. Before each step the orchestrator writes:

```
workspace/
  SPEC/openapi.yaml     # current version only
  SPEC/CHANGES.md       # current version only
  TASK.md               # the prompt (below)
  ...                   # the agent's own code from earlier steps
```

Earlier specs are not kept in `SPEC/` (the agent can read them from its own
git history if it committed them, which is realistic). Future specs, tests
and benchmarks never touch the workspace.

`TASK.md` states the contract and nothing else:

> Implement (or update) the service described by `SPEC/openapi.yaml` in
> **{language}**. `SPEC/CHANGES.md` describes what changed. The service is
> built with `./build.sh` and started with `./start.sh`, which must listen
> on `$PORT`. Both scripts are yours to write and must work in this
> container image. When you are done, stop.

## Grading: the implementation contract

Language-agnostic by convention: the workspace must contain `build.sh` and
`start.sh`. Grading copies the workspace into a **fresh container from the
same language image** (no agent, no network), runs `build.sh` (timed and
metered), then `start.sh`, then polls `GET /health`. The hidden tests and k6
run in the measurement plane and talk to it over HTTP only.

This means the agent never needs Docker-in-Docker, and "works on my
machine" is caught: if it only runs because of something the agent did
interactively, the fresh container fails it.

## Plugging in agent harnesses

Same idea as bbb's `harness.toml`. A harness is benchmarkable if it can run
a prompt to completion non-interactively and use a shell.

```
harnesses/<name>/
  harness.toml   version (pinned), cmd, oneshot flag/args, env,
                 how to point it at a base URL + key
  Dockerfile     FROM a language image, adds the harness binary
```

Images are `language base` x `harness layer`, e.g. `psts-go:1.23` +
`claude-code@x.y.z` -> `psts-go-claude-code`. The language base has the
toolchain and common build tools; the agent may install more (see network).

## Keeping the agent from peeking

| Leak | Mitigation |
| --- | --- |
| The orchestrator repo (tests, future specs) | Only `workspace/` is mounted. The agent container has its own rootfs from the image; nothing else from the host is visible. |
| Earlier/future results, other runs | One workspace per run; nothing shared between containers. |
| Internet search for the API | Low risk (made-up domain), but egress goes through a proxy with an allowlist: the model endpoint plus package registries for the language. Every request is logged. |
| Reading the tests via the grader | The grader runs in a separate container after the agent has stopped. The agent gets no handle on it. |
| Harness config/credentials of the host | The API key lives in the metering proxy, not the sandbox (see below). |

Docker (or rootless Podman) is enough for this. gVisor (`runsc`) is a
one-flag upgrade if we want a stronger boundary, which bbb already showed
working.

## Measuring

### Tokens: a metering proxy

All model traffic goes through a small proxy we own on the host (or a
sidecar). The agent gets `BASE_URL=http://meter:port` and a dummy key; the
proxy holds the real key, forwards, and records per request: input, output,
cache-read and cache-write tokens, model, latency. This is
harness-agnostic, works for streaming, and means the agent never sees a
real credential. It also doubles as the egress choke point for the model.

### CPU, memory, disk: cgroups, via the container runtime

Not as hardcore as it sounds. Every container already gets its own cgroup
v2. The sampler reads, at 1 s intervals:

- `cpu.stat` `usage_usec`: **CPU time** (delta over the step)
- `memory.current`: integrated over time gives **memory-time** (GiB·s);
  `memory.peak` gives the high-water mark
- `io.stat`: bytes read/written

Disk: workspace size before/after (`du`, excluding `.git`) plus the
container's writable layer (`docker ps --size`) for what the agent
installed. Build artefacts are counted at grading.

bbb's `cgroup.py` (delegated root, step cgroups, `memory.peak`) covers the
non-Docker case if we ever run agents as plain processes.

Measured separately per step:

| Phase | Sandbox | Metrics |
| --- | --- | --- |
| develop | agent container | tokens, wall, CPU, memory-time, peak mem, disk delta, # model calls |
| build | grader container | wall, CPU, peak mem, artefact size |
| grade | grader container | tests passed/failed, startup time to `/health` |
| bench | grader container, fixed 2 vCPU / 1 GiB | p50/p95/p99, error rate, pass/fail vs. limit, CPU + mem under load |

### Provenance

Same rule as bbb: a number without provenance is a defect. Each run records
harness + version + image digests, model id, language image digest, spec
versions, test suite commit, host profile, and the exact argv.

## Output

```
results/<run-id>/
  provenance.json
  steps.jsonl          # one record per step and phase
  workspace.bundle     # git bundle of the agent's final workspace
  proxy.jsonl          # every model call (metadata, not content, by default)
  k6/<version>.json
```

## Decisions needed

- **D1. Feedback from hidden tests.** Decided in principle: failures are
  passed back to the agent, as the grouped report from `psts`. Round limit
  still open. Original options: (a) Blind: the agent only gets the
  spec and grading happens after. (b) Blind first, then up to N feedback
  rounds where it gets the failing test names and messages, like a QA bug
  report, and each round is metered. (c) A `check` tool it can call any
  time. Proposal: (b) with N = 3, report rounds-to-green as a metric.
- **D2. What happens after a failed step.** Continue the story with a broken
  implementation (measures recovery), or stop the run there. Proposal:
  continue, and score each step separately.
- **D3. Orchestrator language.** Decided: Go. Tests, benchmarks (vegeta
  instead of k6) and the harness are one Go module. See `docs/TESTS.md`.
- **D4. Runtime.** Docker first, `runsc` as an option. Proposal: yes.
