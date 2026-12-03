# Kennel API 3.3.0

Not every family stays in one household, and the dog goes back and forth.

## Added

- `paying_owner_id` on reservations: the owner who pays. `POST
  /reservations` takes it, every reservation shows it, and
  `GET /reservations?paying_owner_id=...` filters on it.
- `422 not_an_owner`: the `paying_owner_id` of a new reservation is not
  among the animal's owners.
- `409 owner_has_reservations`: deleting an owner who is the paying owner
  of a reservation.

## Changed

- **An animal has `owner_ids` instead of `owner_id`**: one to four owners,
  in the order given, none twice. In requests give either `owner_ids` or
  an inline `owner` (one owner, matched or created as before), not both and
  not neither; `owner_id` in a request is `400 validation_failed`. More
  than four ids, an empty list or the same id twice is
  `400 validation_failed`; an id that is no owner's is `422 unknown_owner`.
  This holds for dogs and cats, imports included.
- **An animal shows `owners` instead of `owner`**: each owner's current name
  and phones, in the order of `owner_ids`.
- An owner's animals are the animals that have them among their owners.
  That is what `GET /owners/{owner_id}/dogs` and `/cats`, the `owner_id`
  filter of `GET /dogs` and `GET /cats`, `409 owner_has_animals` and an
  owner's login go by.
- `POST /reservations`: `paying_owner_id` may be left out (or `null`) when
  the animal has one owner, who then pays. When the animal has several
  owners it is required (`400 validation_failed`). An id that is no
  owner's is `422 unknown_owner`; an owner who is not one of the animal's
  owners is `422 not_an_owner`. These are checked after the animal is found
  and before the booking rules.
- The 10% discount now goes by who pays: it applies when the same owner
  pays another animal's reservation covering any of the same nights. Two
  animals that share an owner get no discount when different owners pay.
- An invoice bills an owner for reservations that owner pays.
  `422 not_owners_reservation` now means a listed reservation has another
  paying owner.
- Changing an animal's owners changes no existing reservation: not its
  paying owner and not its price. An owner taken off an animal stays in
  place.
- `DELETE /owners/{owner_id}`: an owner who has animals is
  `409 owner_has_animals`, as before; otherwise an owner who is the paying
  owner of any reservation is `409 owner_has_reservations`.
- With an `owner` login, an owner reads every animal they are one of the
  owners of, and every reservation of those animals, whoever pays. Their
  invoices are those issued to them.
- Audit entries made from now on show animals with `owner_ids` and
  `owners`, and reservations with `paying_owner_id`. Entries from before
  3.3.0 stay as they were.

## Upgrading

Every animal's `owner_id` becomes the only entry of its `owner_ids`. Every
reservation's `paying_owner_id` is its animal's owner. Prices and invoices
do not change.
