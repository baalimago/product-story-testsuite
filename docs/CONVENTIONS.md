# Conventions

## Layout

```
specs/<semver>/openapi.yaml   # the full spec for that version (OpenAPI 3.1)
specs/<semver>/CHANGES.md     # changelog entry, as handed to the agent
```

The YAML files are the source of truth and are edited by hand, as are the
`CHANGES.md` files. A change to one version usually needs the same change in
every later version of that major.

Every spec is complete and standalone. An agent never needs an earlier spec
to understand the current one, though it will of course have its own earlier
implementation.

## Runtime contract (all versions)

These hold for every implementation, in every language, and are part of what
the tests rely on:

- Listen on `0.0.0.0:${PORT}`, default `8080`.
- `GET /health` returns `200` once the service accepts traffic. The harness
  polls it before running tests or benchmarks.
- State may be kept in memory. It does not need to survive a restart; the
  harness starts a fresh process for every test run.
- JSON in, JSON out. Field names are `snake_case`.
- Timestamps are RFC 3339 in UTC (`2026-11-30T11:00:00Z`); dates are
  `YYYY-MM-DD`.
- IDs are server-generated strings. Clients must treat them as opaque.

## Changelog style

`CHANGES.md` is written as a product team would write it: a short summary,
then **Added**, **Changed**, **Deprecated**, **Removed** and **Fixed**
sections as needed. It describes intent, not implementation. Anything that
looks ambiguous in a changelog is meant to be resolved by reading the spec,
which is authoritative.

## Linting

All specs must pass the spec lint, a Go test: kin-openapi validation plus the suite's
rules (version matches the folder, `CHANGES.md` exists, unique
`operationId`s, described tags):

```
go test ./internal/speclint    # also part of make test / make qa
```
