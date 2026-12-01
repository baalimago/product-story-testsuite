# Prompts

What the agent is told, versioned. A run records which prompt version it
used (`-prompt`, default the highest `v<N>`), so results stay comparable
when the wording changes: never edit a released version, copy it to
`v<N+1>` and change that.

Each version holds:

| File | Sent when | Becomes |
|------|-----------|---------|
| `task.md` | at the start of every spec version | `TASK.md` in the workspace, and the prompt |
| `fix.md` | for each feedback round after failed tests (or, from `v2`, a failed speed gate) | the prompt; the report is `REPORT.md` |

They are Go `text/template`s. Available fields:

| Field | Example |
|-------|---------|
| `{{.Version}}` | `1.1.0` |
| `{{.PreviousVersion}}` | `1.0.0`, empty for the first version |
| `{{.First}}` | true for the first version |
| `{{.Language}}` | `Go 1.27`: the `psts.language` label of the language image, else the folder name |
| `{{.Round}}`, `{{.Rounds}}` | feedback round, and how many are allowed |
| `{{.Database}}` | true when the service gets a Postgres (`psts grade -db`) |

## Versions

- `v1`: the task and fix prompts of the first runs.
- `v2`: the task says the service is load tested once the tests pass, and
  the fix prompt covers a failed speed gate as well as failed tests.
- `v3`: adds "Build it to last." to the task, and with `-db` the facts of
  the provided database (where it is, that it outlives the service, that
  the service runs read-only and may be killed). Nothing more: how to
  build for the long term is left to the agent and what it knows of the
  language and its ecosystem.
