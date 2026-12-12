# Kennel Bench

Kennel Bench (CLI: `psts`) is a benchmark for agentic development, built around a "real" product story: a
kennel (dog daycare) API that evolves through 18 versioned OpenAPI specs.

An agent receives spec `1.0.0` and builds an implementation in a given
language. It then receives each later spec in turn and adapts its
implementation until the hidden test suite passes again. For every step we
record tokens used, wall time and resources (CPU time, memory-time, disk),
and from 1.1.0 a load benchmark of the service that also gates speed (a
service that times out under load fails the version). Runs repeat
(`psts grade -runs N`), and `psts report` compares languages by their mean
and spread, down to the code each run wrote and how the agent worked.

- [`docs/ROADMAP.md`](docs/ROADMAP.md): the 18 versions and the benchmark checkpoints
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
| [`1.5.0`](specs/1.5.0/CHANGES.md) | Owners kept calling to change their phone number, and we edited every one of their dogs by hand. Owners get their own records, matched by phone number, digits only. Partners get a bulk import where every line succeeds or fails on its own. Existing dogs each carry a copy of their owner, and the copies have to become one. |
| [`2.0.0`](specs/2.0.0/CHANGES.md) | We take cats now! They get their own `/cats` beside `/dogs`, everything with a `dog_id` grows a `cat_id` of which exactly one is set, errors are `problem+json`, and "where is this animal?" for an absent one is now `409` instead of `404`, because why not. |
| [`2.1.0`](specs/2.1.0/CHANGES.md) | Cats get `dog_friendly`, dogs get `cat_friendly` (`null` means "we don't know", which counts as "no"), and both must agree before a dog and a cat share a room. And the vet weighs cats in grams: a cat's `weight_kg` and `weight` give way to `weight_g`. |
| [`2.2.0`](specs/2.2.0/CHANGES.md) | An insurer audit found that anyone on the network can delete a dog. Logins with roles, owners who read only their own animals, and an audit log of every change. |
| [`2.3.0`](specs/2.3.0/CHANGES.md) | Half our owners have a work phone. An owner's `phone` becomes `phones`, a list of up to five with the first as primary; lookups, uniqueness and inline owners go by any of them, and `/v1` still shows one. |
| [`3.0.0`](specs/3.0.0/CHANGES.md) | Customers want to book ahead. Check-in is gone, reservations are in, heat becomes date ranges, and every rule above now has to hold on every night of the stay. End dates are exclusive. |
| [`3.1.0`](specs/3.1.0/CHANGES.md) | We're still invoicing from a spreadsheet. Nightly rates per cage size, a price fixed on every reservation when it's booked, two discounts of which only the larger applies, and invoices numbered per year with no gaps. An invoiced reservation can't be cancelled, and old reservations need a price they never had. |
| [`3.2.0`](specs/3.2.0/CHANGES.md) | We bought the kennel across town. Locations, with their own rooms, rates and invoice numbers (`TOWN-2027-000001`). Everything that exists moves to `MAIN`, whose numbering carries on as if nothing happened. |
| [`3.3.0`](specs/3.3.0/CHANGES.md) | Not every family stays in one household. An animal has up to four owners (`owner_ids`), every reservation names the one who pays (`paying_owner_id`), and discounts, invoices and owner logins go by that. |
| [`4.0.0`](specs/4.0.0/CHANGES.md) | Guests get moved for renovations, fights and upgrades, so a stay is no longer one cage. `room_id` and `cage_id` on a reservation give way to `segments`, a move puts the animal in another cage from a given night, and every placement rule now holds per night in whichever cage that night is spent. The nightly rate moves to the segments, moved nights are priced at today's rates, and the discount stays as it was booked. And we take birds: `/birds`, `bird_id`, closed cages for the ones that fly, and no cat in a room with one. |
| [`4.1.0`](specs/4.1.0/CHANGES.md) | The owners want to know whether the second location was a good idea. Occupancy per night and revenue per day or month, per location, for admins only. The reports run over all the history back to 1.0.0, are part of the load test, and must answer as fast as any other request. |
| [`5.0.0`](specs/5.0.0/CHANGES.md) | Three registers, three ids on everything, and the rabbit people are calling. An animal is an animal: `/dogs`, `/cats` and `/birds` become `/animals` with a `species`, and `dog_id`, `cat_id` and `bird_id` become `animal_id`. Every id survives. |

Specs, tests and benchmarks are held back from the agent: it only ever sees
the spec for the step it is working on to deliver that genuine surprise and joy
we all feel as software engineers when product managers keep the customers happy!
