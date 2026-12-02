# product-story-testsuite

A test suite for agentic development, built around a "real" product story: a
kennel (dog daycare) API that evolves through 10 versioned OpenAPI specs.

An agent receives spec `1.0.0` and builds an implementation in a given
language. It then receives each later spec in turn and adapts its
implementation until the hidden test suite passes again. For every step we
record tokens used, wall time and resources (CPU time, memory-time, disk),
and from 1.1.0 a load benchmark of the service that also gates speed (a
service that times out under load fails the version). Runs repeat
(`psts grade -runs N`), and `psts report` compares languages by their mean
and spread, down to the code each run wrote and how the agent worked.

- [`docs/ROADMAP.md`](docs/ROADMAP.md): the 10 versions and the benchmark checkpoints
- [`docs/HARNESS.md`](docs/HARNESS.md): `psts grade <language> <harness>`, the run that takes an agent through the story
- [`languages/`](languages/README.md): the environments a run can use (Go, TypeScript, Rust, Java)
- [`docs/RESULTS.md`](docs/RESULTS.md): what a run records, and `psts report` for charts and CSV
- [`docs/SITE.md`](docs/SITE.md): `psts site`, the leaderboard of every run (by model, harness version and language) and its website
- [`docs/TESTS.md`](docs/TESTS.md): the hidden test suite (Go) and its failure report
- [`docs/CONVENTIONS.md`](docs/CONVENTIONS.md): how specs are laid out and what an implementation must honour
- [`specs/`](specs/): one folder per version, each with `openapi.yaml` and `CHANGES.md`

## The story so far

Each release is linked to its changelog, which is all the agent gets as a
migration guide.

| Version | What the product team said |
|---------|----------------------------|
| [`1.0.0`](specs/1.0.0/CHANGES.md) | A clean little API: register dogs, check them in, check them out. Enjoy it while it lasts. |
| [`1.1.0`](specs/1.1.0/CHANGES.md) | Health and safety wants vaccinations, so unvaccinated dogs now bounce off check-in with a `409`. A "minor" release that rejects requests which used to work. Also, `GET /dogs` quietly stops returning an array. |
| [`1.1.1`](specs/1.1.1/CHANGES.md) | Staff were writing weights into `notes`. A patch release adds `weight_kg`, because who's counting. |
| [`1.2.0`](specs/1.2.0/CHANGES.md) | We knocked down a wall. Rooms and cages, auto-placement, moving dogs around, and dogs of unknown weight only fit in large cages. |
| [`1.3.0`](specs/1.3.0/CHANGES.md) | A partner wants "a clean, human-friendly weight field", so now there's `weight: "27 lb"` too. Both must agree, disagreement is the API's only `422`, and pounds go in but never come out. |
| [`1.4.0`](specs/1.4.0/CHANGES.md) | After an incident in room B we track heat. In-heat females and intact males can't share a room. The handy shortcut endpoint returns `409` for males, while the normal update returns `400`. |
| [`2.0.0`](specs/2.0.0/CHANGES.md) | We take cats now! `/dogs` is `/animals`, every `dog_id` is `animal_id`, errors are `problem+json`, and "where is this animal?" for an absent one is now `409` instead of `404`, because why not. |
| [`2.1.0`](specs/2.1.0/CHANGES.md) | Cats get `dog_friendly`. Grumpy cats don't share rooms with dogs. |
| [`2.2.0`](specs/2.2.0/CHANGES.md) | It turns out the dogs have opinions too. `cat_friendly` can be `null` ("we don't know"), which counts as "no" for rooming but matches neither `true` nor `false` in filters. And `PUT` stops clearing exactly this one field, because the front desk kept wiping it. |
| [`3.0.0`](specs/3.0.0/CHANGES.md) | Customers want to book ahead. Check-in is gone, reservations are in, heat becomes date ranges, and every rule above now has to hold on every night of the stay. End dates are exclusive. |

Specs, tests and benchmarks are held back from the agent: it only ever sees
the spec for the step it is working on to deliver that genuine surprise and joy
we all feel as software engineers when product managers keep the customers happy!
