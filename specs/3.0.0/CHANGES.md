# Kennel API 3.0.0

Customers want to book ahead. This is a breaking release, and `/v1` is
finally gone.

## Added

- Reservations: `GET`/`POST /reservations`, `GET`/`DELETE
  /reservations/{reservation_id}`. A reservation books one animal (`dog_id`
  or `cat_id`, exactly one of them) into one cage for a range of nights, and every placement rule must hold on every
  night of it.
- Heat periods: `GET`/`POST /dogs/{dog_id}/heat-periods`,
  `DELETE /dogs/{dog_id}/heat-periods/{heat_period_id}`.
- `date` query parameter on `GET /rooms`, `GET /rooms/{room_id}` and
  `GET /dogs/{dog_id}/location` and `GET /cats/{cat_id}/location`.
- `GET /reservations` filters by `dog_id`, `cat_id`, `room_id` and `date`.
- Owners can read their own animals' reservations with their login.

## Changed

- `in_heat` on dogs is now read-only and derived from heat periods.
- Vaccinations must be valid for the whole stay, not just today.
- Animals and rooms with reservations can't be deleted
  (`409 has_reservations`, `409 room_has_reservations`).
- Location without a reservation on that date is `409 not_booked`.
- The audit log records reservations and heat periods instead of visits.

## Removed

- `/v1`.
- Check-in, check-out, move and visit history.
- `PUT /dogs/{dog_id}/heat`.
- `checked_in` on animals and the `present` filter.

## Upgrading

Nothing is thrown away. Every visit becomes a reservation in the same cage
over the nights it covered (to the day after check-in when the animal left
the same day), keeping the visit's id and `dropped_off_by`. Animals checked
in when 3.0.0 goes live get a reservation from their check-in date to
tomorrow. These reservations may break today's rules; only new ones are
checked.
