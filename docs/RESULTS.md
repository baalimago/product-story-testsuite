# Results

Every run writes its numbers in a shape meant for analysis, and
`psts report` turns any number of runs into charts and CSV.

```
psts grade go claude-code          # -> results/go-claude-code-<time>/
psts grade rust claude-code
psts report results                # -> report/report.html + runs.csv, versions.csv, steps.csv, bench.csv
```

`report.html` is one self-contained page: a table of runs, totals per run
(tokens, agent time, agent CPU, harness-reported cost) and lines across the
spec versions (tokens so far, tokens per version, agent time, fix rounds,
first-try pass rate, workspace lines, build time, service peak memory,
service crashes) and,
per benchmark scenario, p99 latency and service CPU per request across the
versions.
Colour is the language. The CSVs hold the same numbers for a notebook or a
spreadsheet.

## Files in a results directory

| File | One row per | Use |
|------|-------------|-----|
| `run.json` | run | provenance and totals, with a `versions` summary |
| `steps.jsonl` | phase of a round of a version | the raw measurements |
| `model-calls.jsonl` | model call | tokens and status per call, no content |
| `reports/<v>-r<round>.md`, `.json` | test run | what the agent was told |
| `logs/<v>-r<round>-agent.log` | agent turn | the harness's own output |
| `workspace/` | | the agent's git repo, one commit per step |
| `agent-state/` | | the harness's state, kept for the whole run (Claude Code: session transcripts) |

Every row in `steps.jsonl` carries `run`, `language`, `harness` and
`model`, so rows from many runs can be concatenated and grouped without
joins. `schema` is the format version; it changes when a field changes
meaning or is removed, and `psts report` refuses a schema it doesn't know.

## steps.jsonl

A round is the agent's turn followed by grading: round 0 is the task, 1 and
up are fix rounds. Each round has an `agent`, `build`, `start` and `test`
row, in that order. A build or start that fails is followed directly by a
`test` row with no tests passed. The last round of a version from 1.1.0 on
ends with a `bench` row (see [HARNESS.md](HARNESS.md#benchmarks)).

| Field | Phases | Meaning |
|-------|--------|---------|
| `run`, `language`, `harness`, `model` | all | identity; `run` is the results directory name |
| `version`, `round`, `phase`, `ok` | all | where in the story, and whether the phase succeeded |
| `started`, `seconds` | all | wall time |
| `tokens_input`, `tokens_output`, `tokens_cache_write`, `tokens_cache_read`, `tokens_total` | agent | counted by the meter from the provider's `usage` |
| `model_calls` | agent | calls through the meter |
| `cpu_seconds`, `peak_mem_bytes`, `mem_gib_seconds` | agent, build, test, bench | from the container's cgroup. `test` holds the service's totals over start and tests; `bench` what seeding and the benchmarks added |
| `workspace_files`, `workspace_lines`, `workspace_bytes` | agent | tracked files after the turn, without `SPEC/`, `TASK.md`, `REPORT.md`; lines of text files only |
| `harness_cost_usd`, `harness_turns` | agent | what the harness reports about itself, when it does (Claude Code does) |
| `exit_code` | agent | the harness's exit status |
| `tests_passed`, `tests_total`, `problems` | test | `problems` is the number of distinct root causes in the report |
| `service_crashed`, `service_exit_code`, `service_oom_killed` | test, bench | the service died during the phase, with its exit code (a Rust panic is 101, a Go panic 2; 137 with `service_oom_killed` is the memory limit). Its last 200 log lines are kept in `logs/<v>-r<round>-<phase>-crash.log` |
| `crash_test` | test | the first test whose request got no answer once the service was down: where it died |
| `bench` | bench | one entry per scenario, fields below |
| `detail` | any | why a phase failed or stopped |

## run.json

Provenance: `psts`, `language`, `language_name` (as the task named it),
`harness`, `harness_version`, `model`, `auth`, `prompts`, `images` (image
digests), limits, `max_tokens`, `rounds`, `started`, `ended`, `stopped`.

Totals: `tokens_*`, `model_calls`, `harness_cost_usd`, `agent_seconds`,
`agent_cpu_seconds`, `versions_passed`.

`versions`, one per spec version: `passed`, `fix_rounds`,
`first_try_passed`, `final_passed`, `tests_total`, `tokens_total`,
`model_calls`, `harness_cost_usd`, `agent_seconds`, `agent_cpu_seconds`,
`build_seconds`, `workspace_lines`, `service_peak_mem_bytes`, `service_crashes` (test and bench phases in which the service died, over all rounds), `bench`. `service_crashes` is also summed for the whole run.

Benchmark load: `bench_rate`, `bench_warmup_seconds`, `bench_seconds`,
`bench_animals` (`bench_rate` 0: benchmarks were off). Compare benchmark
numbers only between runs with the same load and limits.

## Benchmark entries

One per scenario, in a `bench` row and in `versions[].bench`, and one row
each in `bench.csv` (with `run`, `language`, `harness`, `model`, `version`).

| Field | Meaning |
|-------|---------|
| `scenario`, `rate`, `seconds` | what ran: requests per second asked for, measured window |
| `requests`, `errors`, `dropped` | requests measured; transport errors, timeouts and unexpected statuses; requests not sent because 512 were already in flight |
| `rps` | successful responses per second |
| `p50_ms`, `p90_ms`, `p99_ms`, `max_ms`, `mean_ms` | latency from when each request was due |
| `cpu_seconds`, `mem_bytes` | the service's CPU time in the measured window, and memory in use at its end |
| `statuses` | count per HTTP status (`error` for no response) |
