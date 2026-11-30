# Kennel API 3.0.0

Customers want to book ahead. This is a breaking release.

## Added

- Reservations: `GET`/`POST /reservations`, `GET`/`DELETE
  /reservations/{reservation_id}`. A reservation books one animal into one
  cage for a range of nights, and every placement rule must hold on every
  night of it.
- Heat periods: `GET`/`POST /animals/{animal_id}/heat-periods`,
  `DELETE /animals/{animal_id}/heat-periods/{heat_period_id}`.
- `date` query parameter on `GET /rooms`, `GET /rooms/{room_id}` and
  `GET /animals/{animal_id}/location`.

## Changed

- `in_heat` on dogs is now read-only and derived from heat periods.
- Vaccinations must be valid for the whole stay, not just today.
- Animals and rooms with reservations can't be deleted
  (`409 has_reservations`, `409 room_has_reservations`).
- Location without a reservation on that date is `409 not_booked`.

## Removed

- Check-in, check-out, move and visit history.
- `PUT /animals/{animal_id}/heat`.
- `checked_in` on animals and the `present` filter.
