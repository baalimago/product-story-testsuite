# Fix the service ({{.Version}}, round {{.Round}} of {{.Rounds}})

The service was graded against `SPEC/openapi.yaml` (version {{.Version}}) and
did not pass: some tests failed, or it was too slow under load. `REPORT.md`
lists the problems, most damaging first: for tests, the request sent and
the response expected and received; for load, what ran and how much of it
timed out.

Fix the service so it follows the spec and keeps up with the load. Fix
causes, not individual tests: the report is a sample, and the hidden suite
checks more than it shows. The rules in `TASK.md` still apply. When you are
done, stop.
