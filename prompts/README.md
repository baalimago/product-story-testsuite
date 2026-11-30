# Prompts

What the agent is told, versioned. A run records which prompt version it
used (`-prompt`, default the highest `v<N>`), so results stay comparable
when the wording changes: never edit a released version, copy it to
`v<N+1>` and change that.

Each version holds:

| File | Sent when | Becomes |
|------|-----------|---------|
| `task.md` | at the start of every spec version | `TASK.md` in the workspace, and the prompt |
| `fix.md` | for each feedback round after failed tests | the prompt; the test report is `REPORT.md` |

They are Go `text/template`s. Available fields:

| Field | Example |
|-------|---------|
| `{{.Version}}` | `1.1.0` |
| `{{.PreviousVersion}}` | `1.0.0`, empty for the first version |
| `{{.First}}` | true for the first version |
| `{{.Language}}` | `Go 1.27`: the `psts.language` label of the language image, else the folder name |
| `{{.Round}}`, `{{.Rounds}}` | feedback round, and how many are allowed |
