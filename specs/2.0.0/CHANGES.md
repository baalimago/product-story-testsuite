# Kennel API 2.0.0

We take cats now. This is a breaking release.

## Added

- Cats. Every animal has a `species` (`dog` or `cat`). Cats need `rabies`
  and `fvrcp` vaccinations.
- Cages have a `species` restriction (`dog`, `cat` or `any`, default `any`).
  Placing an animal in a cage for the other species is
  `409 cage_wrong_species`.
- `GET /animals?species=...`.

## Changed

- **All `/dogs` URLs are now `/animals`**, and `dog_id` is now `animal_id`
  everywhere (paths, visits, vaccinations, cages, locations).
- **Errors are now `application/problem+json`.** The old `error` field is
  now `code`; `message` is now `detail`. Validation errors list the
  offending fields in `invalid_params`. `details.missing` is now `missing`.
- `dog_checked_in` is now `animal_checked_in`.
- `GET /animals/{animal_id}/location` for an animal that is not checked in
  is now `409 not_checked_in` (it was `404`).
- Changing an animal's `species` is not allowed (`409 species_immutable`).

## Removed

- `/dogs` and everything under it.
