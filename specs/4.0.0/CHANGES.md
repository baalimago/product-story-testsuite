# Kennel API 4.0.0

Guests get moved for renovations, fights and upgrades. A stay is no longer
one cage. And the parrot people finally wore us down: we take birds. This
is a breaking release.

## Added

- **Birds, under `/birds`.** `GET`/`POST /birds`, `POST /birds/import`,
  `GET`/`PUT`/`DELETE /birds/{bird_id}`, and under a bird: `vaccinations`
  and `location`. An owner's birds are at `GET /owners/{owner_id}/birds`.
  A bird has a required `flightless` (boolean) and no `neutered`. Like a
  cat it has `weight_g` (grams), `owner_ids` and `owners`, with the same
  cage sizes. `GET /birds?flightless=...` filters on it.
- Birds need one vaccination, `polyomavirus`. It is not a type for dogs or
  cats, and `rabies` is not one for birds (`400 validation_failed`).
- **`bird_id`.** Everything that has `dog_id` and `cat_id` (vaccinations,
  cages, locations, reservations) now has `bird_id` too, and
  `GET /reservations` filters by it. Exactly one of the three is set. A
  reservation is booked with exactly one of them.
- A bird's id is never also a dog's or a cat's id.
- Cages can be restricted to `bird`, and have `closed` (boolean, default
  `false`, set when the room is created).
- A bird that is not `flightless` must be in a closed cage, on every night
  (`409 cage_not_closed`). This is checked after `cage_too_small` and
  before the rules about who shares a room.
- A cat and a bird may never share a room (`409 compatibility_conflict`),
  whatever the cat's `dog_friendly`. Dogs and birds may.
- Birds count as animals wherever the rules say animal: the discount when
  the same owner pays for another animal, `409 owner_has_animals`,
  `409 has_reservations`, and what an owner may read with their login.
- A bird's audit entries have entity `bird`.

- `segments` on reservations: which cage the animal is in for each part of
  the stay, as `{room_id, cage_id, from, to, nightly}`. A new reservation has
  one segment.
- `POST /reservations/{reservation_id}/move` with `{from, cage_id}` or
  `{from, room_id}`: from that night until the end of the stay, the animal
  is in another cage at the same location. Without `cage_id` the cage is
  chosen as in automatic placement.

## Changed

- `room_id` and `cage_id` on reservations are replaced by `segments`.
  `GET /reservations?room_id=` finds reservations with any segment in the
  room.
- Every placement rule holds per night, in whichever cage the animal is in
  that night. A move checks the moved nights, ignoring the reservation
  itself.
- `nightly` moves from a reservation's `price` to its segments. A stay's
  `subtotal` is the sum of its segments, each at its own cage size's rate;
  moved nights are priced at the rates when they are moved. The discount
  is decided at booking and a move doesn't change it.
- A move of an invoiced reservation is `409 invoiced`.
- A move is an `update` of the reservation in the audit log.

## Upgrading

Every existing cage is not closed (`closed: false`).

Every existing reservation becomes one segment in its cage, with `nightly`
from its old price. Its price is unchanged, even when the rates have
changed since it was booked.
