# Kennel API 1.5.0

Owners keep calling to change their phone number, and we edit every one of
their dogs by hand. Owners get their own records. Partners also want to
send us their dog lists in bulk.

## Added

- Owners: `GET`/`POST /owners`, `GET`/`PUT`/`DELETE /owners/{owner_id}`,
  and `GET /owners/{owner_id}/dogs`. `GET /owners?phone=...` finds an owner
  by phone number.
- `owner_id` on dogs, and `GET /dogs?owner_id=...`.
- `POST /dogs/import`: one dog per line (`application/x-ndjson`), up to
  10,000 lines. Each line is imported or rejected on its own; the response
  counts both and lists rejected lines with their error codes.

## Changed

- A dog takes `owner_id` or, as before, an inline `owner`. An inline owner
  is matched to the existing owner with the same phone number, digits only
  (`+358 40 123` and `35840123` are the same), and a new owner is created
  when none matches.
- Dog responses keep the inline `owner`, now read from the owner record, so
  a changed phone number shows on every dog at once.
- Deleting an owner who still has dogs is `409 owner_has_dogs`.

## Upgrading

Every existing dog has its own copy of an owner. Copies with the same
phone number become one owner. When their names differ (a family sharing a
phone), the name on the oldest dog wins.
