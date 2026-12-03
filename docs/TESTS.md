# Hidden tests

Black-box HTTP tests, written in Go, run by `psts grade` against a running
implementation. They are never shown to an agent; only the report they
produce is.

```
psts grade go claude-code       # a full run; see docs/HARNESS.md
psts man | man -l -              # the manual
make qa                          # lint, go test (incl. spec lint)
```

## Layout

| Path | What |
|------|------|
| `internal/suite/` | the framework: registry, version gating, client, assertions, report |
| `internal/tests/v1/` | tests for 1.x (`/dogs`), one file per version that introduced them |
| `internal/tests/animals/` | tests from 2.0.0 on (problem+json), one file per version or theme. The helpers pick the register and id field per version (`/dogs`, `/cats`, `/birds` and `dog_id`... before 5.0.0, `/animals` and `animal_id` from it), so one test serves both. Inputs are written in their oldest shape and `wire` turns them into the version's (`weight_g` for cats from 2.1.0, `phones` from 2.3.0, `owner_ids` from 3.3.0); `ownerID`, `ownerOf` and `phonesOf` read them back the same way. `smoke_test.go` runs them all against a stub to catch harness crashes. |
| `internal/bench/` | the load benchmarks run after each version's last round (see HARNESS.md) |
| `main.go`, `internal/cli/` | entry point and command map (go_away_boilerplate `cmd`, with man page) |
| `cmd/grade/`, `internal/run/` | the grade command and the run loop |
| `internal/sandbox/`, `internal/meter/` | containers and cgroup sampling; the token-metering model proxy |
| `internal/speclint/` | the spec lint, run by `go test` |

## How a test is defined

```go
suite.Test{
    ID:    "v1/visits/check-in/twice-409",          // stable across versions
    Since: "1.0.0", Until: "",                      // [Since, Until)
    Title: "Checking in a dog that is already in is 409 already_checked_in",
    Rule:  "Fails with `409` and code `already_checked_in` if ...", // quoted from the spec
    Run: func(t *suite.T) { ... },
}
```

A test runs for every version in `[Since, Until)`. `Until` is set only when
a later release deliberately breaks it (e.g. the bare-array `GET /dogs`
stops at 1.1.0). Within a major, older tests keep running, so regressions
count.

A test can also carry a `Mount`: an older API that newer versions keep
serving under a path prefix. 2.x serves the 1.5.0 API under `/v1` until
3.0.0, so every 1.x test that still holds at 1.5.0 keeps running in 2.x
against `/v1`, checked against the 1.5.0 spec, with `t.Version()` reporting
1.5.0. The v1 package's `add` sets this for every test without an explicit
`Until`.

A test with `Setup: true` runs before every other test of its version,
whatever the filter, and what it leaves behind holds for the rest. From
2.2.0, `v2/auth/admin-login` reads the agent's `credentials.json` from the
workspace, logs in as admin and sets the token as a header on every later
request (`t.SetHeader`), the durability restart and the benchmark included.

## What every test gets for free

Every response is validated against that version's `openapi.yaml`
(kin-openapi): undocumented status codes, missing required fields, wrong
types and wrong content types are all reported, without the test asking.

## The report

The Markdown report is the text handed back to the agent. Failures are
grouped by root cause and ordered transport → status → body → contract,
then by how many tests each cause breaks. Each group shows the spec rule
(when the whole group shares one), the exact request, expected vs. actual,
and the affected tests. `-max-problems` caps the list so a broken build
doesn't produce a wall of text. The JSON summary keeps everything for
scoring.

## Rules for writing tests

- Test only through HTTP and only what the spec states. If the spec is
  ambiguous, fix the spec rather than guessing in a test.
- Assume the service keeps state between tests: create your own data
  (helpers use unique names) and never assert on global counts.
- Keep dates far from "today" unless the rule is about today.
- Write assertion text as a bug report: "PUT clears omitted `breed` to null".
- Rooms fill up: a test that needs a free cage makes its own room, and the
  check-in helpers make a fresh room when the test doesn't name one. From
  3.0.0, each test books its own far-future dates (`nights`), so stays from
  different tests never share a night.
- A test about check-in, check-out or move sets `Until: "3.0.0"`, where
  reservations replace them.
- There is no reference implementation in the repository: a test is checked
  by reading it against the spec text. When an agent fails a test, first ask
  whether the test or the spec is wrong.
