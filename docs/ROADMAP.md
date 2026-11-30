# Roadmap: the kennel API story

The domain is a dog daycare that later also takes cats. It was picked over
well-trodden domains (todo lists, parcel tracking) so agents can't lean on a
pre-trained reference solution.

Versioning follows semver *as it is practised*, not as it is preached: minor
and patch releases occasionally tighten behaviour or add fields, the way real
APIs do.

## Versions

| # | Version | Kind | What changes | The "real-world" wrinkle |
|---|---------|------|--------------|--------------------------|
| 1 | `1.0.0` | initial | Dogs CRUD, check-in / check-out, visit history. | None. The clean baseline. |
| 2 | `1.1.0` | minor | Vaccination records per dog. Unvaccinated dogs (or expired vaccines) are refused at check-in. List endpoints gain pagination and filters (`vaccinated`, `present`). | A "minor" that rejects requests that used to succeed. `GET /dogs` switches from a bare array to a paginated envelope. |
| 3 | `1.1.1` | patch | Adds `weight_kg` (number) to dogs. | A field added in a patch release. |
| 4 | `1.2.0` | minor | Rooms and cages. Check-in assigns a room and cage (auto or requested). Endpoints list rooms, their cages and occupants; `GET /dogs/{id}/location` returns `{room, cage}`. | Check-in body becomes optional-but-meaningful; capacity limits introduce new 409s. |
| 5 | `1.3.0` | minor | "Clean API" `weight` string (`"12.5kg"`, `"27 lb"`). | Must stay in sync with `weight_kg` whichever is written; conflicting values in one request are a 422; output is always normalised to kg. |
| 6 | `1.4.0` | minor | Heat status for female dogs (`in_heat`, `null` for males). | A dog in heat cannot share a room with intact males, which affects check-in *and* moving dogs between cages. |
| 7 | `2.0.0` | **major** | Cats. `/dogs` becomes `/animals` with a `species` discriminator. Cages get a species restriction. Errors move to `application/problem+json`. | IDs and URLs change; vaccination schemas differ per species. |
| 8 | `2.1.0` | minor | Cats get `dog_friendly`. A non-dog-friendly cat can't be roomed with dogs. | Defaults for cats created before the field existed. |
| 9 | `2.2.0` | minor | Dogs get `cat_friendly`. Mixed rooms require *both* sides to be friendly. | Asymmetric defaults for older records; placement validation now spans heat, species and friendliness. |
| 10 | `3.0.0` | **major** | Reservations over date ranges replace instant check-in. Conflicts (vaccine expiry on the date, heat, friendliness, capacity) are validated across the whole stay. | Time becomes a dimension in every rule built so far. |

Each version folder holds the full spec plus a `CHANGES.md` written the way a
real changelog would be, which is the only "migration guide" the agent gets.

## Benchmarks

Correctness tests run at every step. On top of that, selected versions carry a
load benchmark with hard latency limits. Failing the limit fails the step,
just like a failing test.

**Tooling.** [k6](https://k6.io/), driven from outside the implementation's
container, so it is language-agnostic. The implementation runs with fixed
resource limits (proposed: 2 vCPU, 1 GiB RAM) so results are comparable
across languages and agents.

**Shape of a run.** Seed data through the public API, warm up for 30 s, then
drive a constant arrival rate for 2 min. A run passes when the latency
percentile stays under the limit and fewer than 0.1 % of requests fail.

**Checkpoints** (numbers are starting proposals, to be calibrated against a
reference implementation before they are frozen):

| At version | Scenario | Seed | Load | Limit |
|------------|----------|------|------|-------|
| `1.1.0` | Filtered, paginated dog listing plus check-in/out churn | 10k dogs | 500 req/s | p99 < 50 ms |
| `1.2.0` | Room occupancy and dog location lookups during check-in churn | 10k dogs, 50 rooms × 40 cages | 500 req/s | p99 < 50 ms |
| `2.2.0` | Placement validation (heat, species, friendliness) under mixed reads/writes | 20k animals | 300 req/s | p99 < 100 ms |
| `3.0.0` | Reservation creation with conflict checks over long date ranges | 20k animals, 100k reservations | 200 req/s | p99 < 150 ms |

**Benchmarks are cumulative.** Once a benchmark is introduced it is re-run at
every later step (adapted to that version's URLs and shapes), so a change that
regresses an earlier hot path fails just as a regressed test would.

## Plan

1. Roadmap (this document). ✅
2. Conventions doc plus the `1.0.0` baseline spec. ✅
3. Specs `1.1.0` to `3.0.0`, each with `CHANGES.md`, all linted.
4. Review the series, then design the hidden test suite and the k6 scenarios.
