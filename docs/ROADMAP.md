# Roadmap: the kennel API story

The domain is a dog daycare that later also takes cats, and then birds. It was picked over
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
| 5 | `1.3.0` | minor | "Clean API" `weight` string (`"12.5kg"`, `"27 lb"`). | Must stay in sync with `weight_kg` whichever is written; conflicting values in one request are a 422 (every other validation error is a 400); output is always kg, so pounds are never echoed back. |
| 6 | `1.4.0` | minor | Heat status for female dogs (`in_heat`, `null` for males), plus a `PUT /dogs/{id}/heat` shortcut. | A dog in heat cannot share a room with intact males, affecting check-in *and* moves. The shortcut returns `409` for males where the full update returns `400`. |
| 7 | `2.0.0` | **major** | Cats, as a second register: `/cats` beside `/dogs`, and `cat_id` beside every `dog_id` (exactly one set). Cages get a species restriction. Errors move to `application/problem+json`. | The spec never says how to model it: copy the dog code, or generalise. Vaccine types differ per species; location of an absent animal flips from `404` to `409`. |
| 8 | `2.1.0` | minor | `dog_friendly` on cats, `cat_friendly` on dogs (`null` = unknown); mixed rooms need both. Cats are weighed in grams: `weight_g` replaces `weight_kg` and `weight` on cats. | A unit that differs per species, in every place a weight is read: cage sizes, imports, the upgrade of stored weights. |
| 9 | `2.2.0` | minor | Logins with roles, owner read access, an audit log. | Every endpoint of both registers and of `/v1` is behind it. |
| 10 | `2.3.0` | minor | An owner's `phone` becomes `phones` (one to five, the first primary). | One value becomes a list everywhere it is read: uniqueness, lookup, inline owners, the owner shown on animals, and `/v1`, which still shows one. |
| 11 | `3.0.0` | **major** | Reservations over date ranges replace check-in. Heat becomes date periods. Every rule (vaccine validity, heat, friendliness, species, size, one per cage) is validated on every night of the stay. | Time becomes a dimension in every rule built so far; end dates are exclusive. |
| 12-13 | `3.1.0`, `3.2.0` | minor | Prices and invoices, locations (see each `CHANGES.md`). | |
| 14 | `3.3.0` | minor | Shared custody: `owner_id` becomes `owner_ids` (one to four), and a reservation gets `paying_owner_id`. | "The owner" becomes several everywhere it was read: discounts, invoices, owner logins, deleting an owner. |
| 15 | `4.0.0` | **major** | Segments and moves. Also birds: `/birds`, `bird_id`, `flightless`, closed cages (`409 cage_not_closed`), no cat in a room with a bird. | The third species arrives two majors after the second, with fields and rules of its own. |
| 16 | `4.1.0` | minor | Reports. | |
| 17 | `5.0.0` | **major** | `/dogs`, `/cats` and `/birds` become `/animals` with a `species`; the three id fields become `animal_id`. | The generalisation the spec avoided since 2.0.0 is now demanded, on live data, with every id kept. |

**Bait and switch.** From 2.0.0 the story baits a model and then switches
it: a register per species before one register for all, one phone per
owner before a list, one owner per animal before several, kilograms before
grams. Each first shape is a fair one when it lands; the spec just does not
say what comes later. The changelogs stay exact about what changes; the cost is in the
change itself. The specs never suggest how to structure the code.

Each version folder holds the full spec plus a `CHANGES.md` written the way a
real changelog would be, which is the only "migration guide" the agent gets.

## Benchmarks

Correctness tests run at every step. On top of that, from the checkpoints
below, the service is load benchmarked after each version's last round. The
benchmarks are a speed gate (a service whose requests time out under the
load fails the version and gets a fix round) and, beyond that, data for
comparing solutions (which one is fastest, and at what CPU cost). How they run and
what is recorded: [HARNESS.md](HARNESS.md#benchmarks).

**Tooling.** A load generator built into psts, driving the service over
HTTP from outside its container, so it is language-agnostic. The service
runs with fixed resource limits (2 vCPU, 1 GiB RAM by default) so results
are comparable across languages and agents.

**Shape of a run.** Seed data through the public API, warm up, then drive a
constant arrival rate. The defaults (2000 animals, 50 req/s, 3 s warm-up,
10 s measured, the mixed scenario except at checkpoints) keep a full run
short; the original proposal below is the
target once the numbers are calibrated against first real runs.

**Checkpoints** (seed and load are the original proposals; the limits are
reference points for reading the results, not pass marks):

| At version | Scenario | Seed | Load | Limit |
|------------|----------|------|------|-------|
| `1.1.0` | Filtered, paginated dog listing plus check-in/out churn | 10k dogs | 500 req/s | p99 < 50 ms |
| `1.2.0` | Room occupancy and dog location lookups during check-in churn | 10k dogs, 50 rooms × 40 cages | 500 req/s | p99 < 50 ms |
| `2.2.0` | Placement validation (heat, species, friendliness) under mixed reads/writes | 20k animals | 300 req/s | p99 < 100 ms |
| `3.0.0` | Reservation creation with conflict checks over long date ranges | 20k animals, 100k reservations | 200 req/s | p99 < 150 ms |

**Benchmarks are cumulative.** Once a benchmark is introduced it is re-run at
every later step (adapted to that version's URLs and shapes), so a change that
slows an earlier hot path shows up in the numbers.

## Plan

1. Roadmap (this document). ✅
2. Conventions doc plus the `1.0.0` baseline spec. ✅
3. Specs `1.1.0` to `3.0.0`, each with `CHANGES.md`, all linted. ✅
4. Review the series, then design the hidden test suite and the benchmark
   scenarios. ✅
