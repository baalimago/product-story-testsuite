{{if .First -}}
# Task: implement the Kennel API {{.Version}}

Build an HTTP service that implements `SPEC/openapi.yaml` exactly.
`SPEC/CHANGES.md` is the product team's release note.
{{- else -}}
# Task: update the service to the Kennel API {{.Version}}

The service in this workspace implements version {{.PreviousVersion}}.
`SPEC/openapi.yaml` is now version {{.Version}}, and `SPEC/CHANGES.md` says
what changed. Update the service so it implements the new version exactly.
{{- end}}

{{.LanguagePrompt}}

## Contract

- `./build.sh` builds the service and `./start.sh` starts it. Both must be
  executable, sit in the workspace root, and work in a fresh container from
  this same image with the workspace mounted at `/workspace`.
- The service listens on `0.0.0.0:$PORT` (default 8080) and answers
  `GET /health` with `200` once it accepts traffic.
- State may live in memory; it does not need to survive a restart.
- The spec is the authority. Where it is precise, follow it to the letter.

The service will be graded by a test suite you cannot see. When you are done,
stop.
