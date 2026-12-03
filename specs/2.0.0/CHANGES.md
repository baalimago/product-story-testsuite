# Kennel API 2.0.0

We take cats now. This is a breaking release, so the 1.x API stays
available under `/v1` while clients move over.

## Added

- **Cats, under `/cats`.** `GET`/`POST /cats`, `POST /cats/import`,
  `GET`/`PUT`/`DELETE /cats/{cat_id}`, and under a cat: `vaccinations`,
  `check-in`, `check-out`, `move`, `visits` and `location`. An owner's cats
  are at `GET /owners/{owner_id}/cats`. A cat has no `in_heat`, and there
  is no `/cats/{cat_id}/heat`.
- Cats need `rabies` and `fvrcp` vaccinations. A vaccination's `type` must
  be one the animal's species uses, otherwise `400 validation_failed`.
- **`cat_id`.** Everything that has a `dog_id` (visits, vaccinations, cages,
  locations) now has a `cat_id` too. Exactly one of the two is set; the
  other is `null`.
- A cat's id is never also a dog's id. `/dogs/{dog_id}` with a cat's id is
  `404 not_found`, and the other way round.
- Cages have a `species` restriction (`dog`, `cat` or `any`, default `any`).
  Placing an animal in a cage for another species is
  `409 cage_wrong_species`.
- **`/v1`.** The Kennel API 1.5.0 is served unchanged under `/v1`
  (`/v1/dogs`, `/v1/owners`, `/v1/rooms`, ...) until 3.0.0, on the same data.
  It only sees dogs: a cat is `404` there, and a cage holding a cat shows
  `dog_id: null` but is not free. Every 2.0.0 rule still holds for changes
  made through `/v1`, answered with the closest 1.x error code.

## Changed

- **Errors are now `application/problem+json`**, also for `/owners`. The old
  `error` field is now `code`; `message` is now `detail`. Validation errors
  list the offending fields in `invalid_params`. `details.missing` is now
  `missing`, `details.owner_id` is now `owner_id`, and an import's per-line
  `error` is now `code`.
- `dog_checked_in` is now `animal_checked_in`, and `owner_has_dogs` is now
  `owner_has_animals`. An owner with a dog or a cat can't be removed.
- `GET /dogs/{dog_id}/location` for a dog that is not checked in is now
  `409 not_checked_in` (it was `404`). The same goes for cats.
- An inline `owner` on a cat is matched by phone number against all owners,
  as it is for dogs: a dog and a cat can have the same owner.
