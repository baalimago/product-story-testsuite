# The website

`psts site` builds the public website of the benchmark from finished runs:

```
psts site results                 # -> site/
psts site -out public results     # somewhere else
```

It reads the same results directories as `psts report`, plus the
`CHANGES.md` of every version in `specs/` (`-specs`) for the story's
changelog lines. The output is static: each page carries its own styles,
script and data, so `site/` can be opened from disk or served by anything
(GitHub Pages, a bucket, any static file server).

| Page | What it shows |
|------|---------------|
| `index.html` | the headline finding, the release board (every run, release by release: first try, fix rounds, too slow, failing), spend across the story, languages compared |
| `story.html` | the releases with the product team's opening line from each changelog, the hidden test count, where load scenarios start, and how the runs did at each |
| `results.html` | one chart that switches between spend so far, spend per release, tokens, agent time, fix rounds, service memory and p99 latency; languages compared; every failed release and why; every run; the setup |
| `method.html` | how a release is graded, what the agent sees, the database and speed gate, what is counted and how to read it |
| `site.json` | the per-run, per-release numbers the charts draw |
| `data/*.csv` | the CSV files of `psts report` |

Every finding on the site is worked out from the data at build time
(cheapest language, most releases passed, where runs first broke, the
costliest release), so the text never says more than the runs do.

Languages are compared over **complete** runs: a run that was stopped
(`stopped` in run.json) shows on the release board and in the run table,
but stays out of the means. A language whose numbers rest on one complete
run is flagged in the headline.

Each language keeps its colour on every build (TypeScript blue, Rust
orange, Go green, Java magenta; others grey), checked for colour-blind
separation in light and dark mode. Green, amber and red are only used for
outcomes, always with a symbol.

The pages are `internal/site/assets/*.html`, Go `html/template` files
around a shared `layout.html` and `parts.html`; styles in `site.css`, the
chart script in `site.js`.
