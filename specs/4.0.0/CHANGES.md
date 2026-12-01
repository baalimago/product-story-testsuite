# Kennel API 4.0.0

Guests get moved for renovations, fights and upgrades. A stay is no longer
one cage. This is a breaking release.

## Added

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

Every existing reservation becomes one segment in its cage, with `nightly`
from its old price. Its price is unchanged, even when the rates have
changed since it was booked.
