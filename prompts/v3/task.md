{{if .First -}}
# Task: build the Kennel API {{.Version}}

Build an HTTP service that implements `SPEC/openapi.yaml` exactly, in
{{.Language}}. `SPEC/CHANGES.md` is the product team's release note. Build
it to last.
{{- else -}}
# Task: update the service to the Kennel API {{.Version}}

The service in this workspace implements version {{.PreviousVersion}}.
`SPEC/openapi.yaml` is now version {{.Version}}, and `SPEC/CHANGES.md` says
what changed. Update the service so it implements the new version exactly.
Build it to last.
{{- end}}

## Rules

- Write the service in {{.Language}}. Everything else is your choice:
  frameworks, libraries, tools, storage, structure.
- You are root in this container and the network is open. Install whatever
  you need.
- `./build.sh` builds the service and `./start.sh` starts it, listening on
  `0.0.0.0:$PORT` and answering `GET /health` with `200` once ready.
- Both run in a fresh container of the same base image, with only this
  workspace mounted at `/workspace`. Anything the service needs beyond the
  base image must be installed by those scripts or live in the workspace.
{{- if .Database}}
- The service keeps its data in PostgreSQL 17 at `$DATABASE_URL` (also in
  the usual `PG*` variables). The database outlives the service: it holds
  the data of every earlier version, and the service may be killed and
  started again at any moment. The workspace is read-only to the service
  and `/tmp` starts empty.
- `$DATABASE_URL` in this container is a scratch copy of the graded data,
  yours to change. `./build.sh` runs without a database.
{{- end}}

A test suite you cannot see grades the service against the spec. Once the
tests pass, the service is also load tested with realistic data volumes on
limited CPU and memory; one whose requests time out under that load fails
too. When you are done, stop.
