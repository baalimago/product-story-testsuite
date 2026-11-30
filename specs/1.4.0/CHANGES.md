# Kennel API 1.4.0

After an incident in room B we now track heat.

## Added

- `in_heat` on dogs (`null` for males).
- `PUT /dogs/{dog_id}/heat` to flip it quickly from the front desk.
- `GET /dogs?in_heat=true`.

## Changed

- A dog in heat and an intact male can no longer be in the same room.
  Check-in and move fail with `409 heat_conflict`, and automatic placement
  avoids such rooms.
