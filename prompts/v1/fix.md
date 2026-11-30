# Fix the failing tests ({{.Version}}, round {{.Round}} of {{.Rounds}})

The service was graded against `SPEC/openapi.yaml` (version {{.Version}}) and
some tests failed. `REPORT.md` lists the problems, most damaging first, with
the request sent and the response expected and received.

Fix the service so it follows the spec. Fix causes, not individual tests:
the report is a sample, and the hidden suite checks more than it shows. The
rules in `TASK.md` still apply. When you are done, stop.
