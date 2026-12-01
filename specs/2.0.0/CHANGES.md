# Kennel API 2.0.0

We take cats now. This is a breaking release, so the 1.x API stays
available under `/v1` while clients move over.

## Added

- Cats. Every animal has a `species` (`dog` or `cat`). Cats need `rabies`
  and `fvrcp` vaccinations.
- Cages have a `species` restriction (`dog`, `cat` or `any`, default `any`).
  Placing an animal in a cage for the other species is
  `409 cage_wrong_species`.
- `GET /animals?species=...`.
- **`/v1`.** The Kennel API 1.5.0 is served unchanged under `/v1`
  (`/v1/dogs`, `/v1/owners`, `/v1/rooms`, ...) until 3.0.0, on the same data.
  It only sees dogs: a cat is `404` there, and a cage holding a cat shows
  `dog_id: null` but is not free. Every 2.0.0 rule still holds for changes
  made through `/v1`, answered with the closest 1.x error code.

## Changed

- **All `/dogs` URLs are now `/animals`**, and `dog_id` is now `animal_id`
  everywhere (paths, visits, vaccinations, cages, locations). That includes
  `/dogs/import` (now `/animals/import`, one `AnimalInput` per line) and
  `/owners/{owner_id}/dogs` (now `/owners/{owner_id}/animals`).
- **Errors are now `application/problem+json`**, also for `/owners`. The old
  `error` field is now `code`; `message` is now `detail`. Validation errors
  list the offending fields in `invalid_params`. `details.missing` is now
  `missing`, `details.owner_id` is now `owner_id`, and an import's per-line
  `error` is now `code`.
- `dog_checked_in` is now `animal_checked_in`, and `owner_has_dogs` is now
  `owner_has_animals`.
- `GET /animals/{animal_id}/location` for an animal that is not checked in
  is now `409 not_checked_in` (it was `404`).
- Changing an animal's `species` is not allowed (`409 species_immutable`).

## Removed

- `/dogs` and everything under it, outside `/v1`.
