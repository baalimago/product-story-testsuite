# Hidden tests

Black-box HTTP tests, written in Go, run by `psts test` against a running
implementation. They are never shown to an agent; only the report they
produce is.

```
psts test -version 1.1.0 -base-url http://localhost:8080 \
          -report report.md -json summary.json
psts list -version 1.1.0
psts man | man -l -           # the manual
make check SPEC=1.1.0         # against the reference implementation
make check-all
make qa                       # lint, unit tests, spec lint, check-all
```

## Layout

| Path | What |
|------|------|
| `internal/suite/` | the framework: registry, version gating, client, assertions, report |
| `internal/tests/v1/` | tests for 1.x, one file per version that introduced them |
| `reference/kennel/` | reference implementation; `KENNEL_VERSION` selects behaviour |
| `main.go`, `internal/cli/` | entry point and command map (go_away_boilerplate `cmd`, with man page) |
| `cmd/test/`, `cmd/list/`, `cmd/specs/` | one package per command |
| `internal/speclint/` | `psts specs lint` |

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
- New tests must pass against `reference/kennel` (`make check-all`), and a
  deliberately broken reference should fail them.
