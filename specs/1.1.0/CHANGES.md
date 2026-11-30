# Kennel API 1.1.0

Health and safety asked us to stop letting unvaccinated dogs in, and the
front desk asked for a list they can actually scroll.

## Added

- Vaccination records: `GET`/`POST /dogs/{dog_id}/vaccinations` and
  `DELETE /dogs/{dog_id}/vaccinations/{vaccination_id}`.
- `vaccinated` on every dog.
- `GET /dogs` filters: `vaccinated`, `present`.
- Pagination (`limit`, `cursor`) on `GET /dogs` and `GET /dogs/{dog_id}/visits`.
- Error responses may carry a `details` object.

## Changed

- Check-in now requires the dog to be fully vaccinated (rabies, DHPP,
  bordetella, none expired). Otherwise: `409 vaccination_missing`.
- `GET /dogs` and `GET /dogs/{dog_id}/visits` now return
  `{ "items": [...], "next_cursor": ... }` instead of a bare array.
