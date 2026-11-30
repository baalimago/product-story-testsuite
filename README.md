# product-story-testsuite

A test suite for agentic development, built around a "real" product story: a
kennel (dog daycare) API that evolves through 10 versioned OpenAPI specs.

An agent receives spec `1.0.0` and builds an implementation in a given
language. It then receives each later spec in turn and adapts its
implementation until the hidden test suite (and, at checkpoints, the load
benchmark) passes again. For every step we record tokens used, wall time and
resources (CPU time, memory-time, disk).

- [`docs/ROADMAP.md`](docs/ROADMAP.md): the 10 versions and the benchmark checkpoints
- [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md): how specs are laid out and what an implementation must honour
- [`specs/`](specs/): one folder per version, each with `openapi.yaml` and `CHANGES.md`

Specs, tests and benchmarks are held back from the agent: it only ever sees
the spec for the step it is working on.
