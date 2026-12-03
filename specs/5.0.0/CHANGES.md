# Kennel API 5.0.0

Three registers, three ids on everything, and the rabbit people are
calling. An animal is an animal. This is a breaking release.

## Added

- **`/animals`.** One register for every animal: `GET`/`POST /animals`,
  `POST /animals/import`, `GET`/`PUT`/`DELETE /animals/{animal_id}`, and
  under an animal: `vaccinations`, `location` and `heat-periods`. An
  owner's animals are at `GET /owners/{owner_id}/animals`.
- `species` on every animal (`dog`, `cat` or `bird`): required when
  registering or replacing one, and on every line of an import. Each
  species keeps its own fields and rules. A missing or unknown `species` is
  `400 validation_failed`; a `PUT` with another species than the animal has
  is `409 species_immutable`.
- `GET /animals?species=...`. Without it, every species is listed together,
  ordered by `created_at`. The filters `in_heat`, `cat_friendly`,
  `dog_friendly` and `flightless` only ever match the species that has the
  field.
- A heat period for a cat or a bird is `409 not_applicable`, as it is for a
  male dog.

## Changed

- **`dog_id`, `cat_id` and `bird_id` are now `animal_id`**, everywhere:
  vaccinations, cages, locations, heat periods, reservations, and the
  `GET /reservations` filter. A reservation is booked with `animal_id`.
- New audit entries for animals have entity `animal`.

## Removed

- `/dogs`, `/cats` and `/birds`, and everything under them, including
  `/owners/{owner_id}/dogs`, `/cats` and `/birds`.

## Upgrading

Every dog, cat and bird keeps its id and is an animal with that `species`.
Whatever had one of `dog_id`, `cat_id` and `bird_id` set has that id as its
`animal_id`. Audit entries from before 5.0.0 stay as they were, with entity
`dog`, `cat` or `bird`.
