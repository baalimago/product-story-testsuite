# The leaderboard

`psts site` keeps a leaderboard of every run and builds its website.

```
psts grade -runs 3 go claude-code          # -> results/...
psts site results                          # add the runs, build site/
git add leaderboard && git commit -m "Runs: go, Sonnet 5.5, Claude Code 2.1.333"
```

## The archive

`leaderboard/runs/<started>-<run>/` holds each run's `run.json` and
`steps.jsonl`: everything the page needs, small enough to commit (no
workspace, logs or database). `psts site <results-dir>...` copies runs in,
replacing a copy that is already there, then builds from every run in the
archive. Without results directories it only rebuilds. `-board ""` skips
the archive and builds from the given runs alone.

Every run records the models that answered (`models` in run.json, from the
harness's own logs, most spent first) and the harness version, so runs of
new models and new Claude Code versions sit next to the old ones. Runs from
before `models` existed get it from their agent logs when they are added.

## What is compared with what

Runs are grouped into **stories**: the same prompts, session length,
database, speed gate, fix rounds and first version. Runs from different
stories did different work, so the page shows one story at a time (newest
first) and never mixes them. Within a story an **entry** is one language,
model, harness and harness version; the leaderboard ranks entries by
releases passed (mean of complete runs), ties to the cheaper. Stopped runs
are drawn but stay out of the means.

## The page

One `index.html`, with its data inlined (also as `site.json`, and the
`psts report` CSVs in `data/`):

- **Method:** the story as a track of releases (hover for each changelog's
  opening line; majors large, ⚡ where a load test starts) and the line
  every release goes through.
- **Filters:** story, model, harness version, language. Every chart and
  table below follows them.
- **Leaderboard:** entries ranked, a tick per run when there are several.
- **Cost against distance:** a dot per run, spend against releases passed.
- **Through the story:** per release, spend so far, spend, tokens, agent
  minutes, service memory or p99 latency, a line per entry.
- **Every run:** each release's outcome per run, with why it failed.
- **Table view:** the leaderboard as a table.

Languages keep fixed colours (TypeScript blue, Rust orange, Go green, Java
magenta, others grey), checked for colour-blind separation in light and
dark mode; with several models in view, lines are dashed by model.

Source: `internal/site` (`assets/` holds the template, CSS and the chart
script).
