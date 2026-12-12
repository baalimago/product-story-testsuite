# The leaderboard

`psts site` keeps a leaderboard of every run and builds its website.

```
psts grade -runs 3 go claude-code          # -> results/...
psts site results                          # add the runs, build site/
git add leaderboard && git commit -m "Runs: go, Sonnet 5.5, Claude Code 2.1.333"
```

## The archive

`leaderboard/runs/<started>-<run>/` holds each run's `run.json` and
`steps.jsonl`, and `analysis.json` when the run was added with its
workspace: the code and agent numbers of `psts report` per version (see
[RESULTS.md](RESULTS.md)) and a cut-down fingerprint of the code (512
hashes a version), from which the page compares runs to within about two
points of the exact similarity. Together everything the page needs, about
200 KB a run, small enough to commit (no workspace, logs or database). `psts site <results-dir>...` copies runs in,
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
  table below follows them. "Average over" merges the runs left by the
  filters into one row per language, per model or per harness: the mean
  of those runs, so a combination with more runs weighs more. Similarity
  is only drawn per combination.
- **Leaderboard:** entries ranked, a mark per run. When every entry passes
  every release the bars show what a run costs, since full bars for all
  would say nothing. "By cost" and "By time" choose what breaks
  ties and what those bars show: spend, or the wall time the agent worked.
- **Cost against distance:** a dot per run, spend against releases passed;
  when every run passed everything, spend against fix rounds, with the
  spend axis drawn around the runs.
- **Through the story:** per release, a line per entry: tokens so far
  ("Cost in tokens"), tokens, spend, agent minutes, build time, code
  lines, lines changed, similarity between the entry's runs, service
  memory or p99 latency.
- **Every run:** each release's outcome per run, with why it failed.
- **The work and the code:** per entry, means over its complete runs:
  tokens, spend, agent and build minutes, fix rounds, clean first tries,
  the agent's tool calls, test runs, curl calls and builds, then code
  lines, lines changed, tests written, dependencies, files touched per
  release, rewrites, how much of the first release's code is left,
  regressions and similarity.
- **How alike the solutions are:** for each entry with two runs or more,
  every pair at the last release.
- **The note at the end:** the harnesses psts supports that have no run in
  the archive, and what three runs per language cost on the newest story.
  Then every frontier model on every harness that can reach it, without
  the pairs the archive has: the tokens of those three runs per language
  at the model's list price. A provider's frontier models and API hosts
  are `frontier` and `hosts` in `internal/pricing/<provider>.json`; a
  harness reaches a model when one of its `Auth` upstreams is such a host.
- **Table view:** the leaderboard as a table.

Languages keep fixed colours (TypeScript blue, Rust orange, Go green, Java
magenta, others grey), checked for colour-blind separation in light and
dark mode; with several models in view, lines are dashed by model.

Source: `internal/site` (`assets/` holds the template, CSS and the chart
script).


## Search engines, link previews and agents

The page draws its results with JavaScript, which crawlers and AI agents
mostly don't run, so `psts site` also writes what they read:

- `<head>`: title and description, canonical URL, Open Graph and Twitter
  card tags with `og.png` (1200×630, a committed asset in
  `internal/site/assets/`), and schema.org JSON-LD (the site, and the
  leaderboard as a `Dataset` with its downloads).
- A `<noscript>` leaderboard: one table per story, ranked like the page.
- `index.md` (also `llms-full.txt`): the page as Markdown, questions as
  headings, the leaderboard tables and the release story.
- `llms.txt` (llmstxt.org): what the benchmark is, then links to the
  Markdown, the data and the method docs.
- `robots.txt` (every crawler welcome, AI ones included) and `sitemap.xml`.
- Icons: `favicon.ico`, `favicon-32.png`, `favicon.svg`, `apple-touch-icon.png`,
  and `site.webmanifest` with 192 and 512 px icons.

The deploy builds with `-fetch` (`make site SITEFLAGS=-fetch`): the page
loads `site.json` instead of inlining it, which halves the HTML. Without
it the page carries its data and works opened from disk. Title (≤ 60
characters) and description (110 to 160) are sized for the opengraph.to
checker.

Links are absolute, to `-url` (default
https://product-story-testsuite.wasmer.app). The name and summary are
constants at the top of `internal/site/seo.go`.

## Publishing

`make deploy` builds psts, builds the page from the archive and publishes
`site/` to Wasmer Edge as the app in `app.yaml`, served by
`wasmer/static-web-server` (`wasmer.toml`). It needs the `wasmer` CLI and
`wasmer login`. Each deploy publishes the package with its patch version
bumped, which rewrites `version` in `wasmer.toml`.

Every push to `main` also deploys: `.github/workflows/deploy-site.yml`
runs `make site` and `wasmer deploy` with the repository secret
`WASMER_TOKEN` (a Wasmer API token for the app's owner). It sets the
package's patch version to the current Unix time instead of `--bump`, so
each run publishes a new version without committing `wasmer.toml`.
