# Kennel API 2.1.0

## Added

- `dog_friendly` on cats (defaults to `false`).
- `GET /animals?dog_friendly=...`.

## Changed

- A cat that is not dog friendly can't share a room with any dog.
  Placement that breaks this is `409 compatibility_conflict`.
