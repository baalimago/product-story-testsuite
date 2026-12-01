# Kennel API 3.2.0

We bought the kennel across town.

## Added

- `/locations`: list (filter by `code`), create, read, replace. Each
  location has a unique `code` (2 to 8 capital letters or digits). Admins
  create and change them.
- `location_id` on rooms (required when creating one) and on reservations
  (from the room). `GET /rooms`, `GET /reservations` and `GET /invoices`
  filter by it, and `POST /reservations` can limit automatic placement to a
  location.
- Rates per location: `GET`/`PUT /locations/{location_id}/prices`. A new
  location starts with `MAIN`'s rates.

## Changed

- `GET`/`PUT /prices` are now the rates of location `MAIN`. A reservation
  is priced at its own location's rates.
- An invoice is for one location (`409 mixed_locations`) and has its
  `location_id`. Its number starts with the location's code:
  `TOWN-2027-000001`, sequential per location and year.
- `GET /invoices` is ordered by when invoices were issued.

## Upgrading

Everything that exists moves to a location called Main (code `MAIN`).
Existing invoice numbers don't change, and `MAIN`'s numbering carries on
from the last existing number.
