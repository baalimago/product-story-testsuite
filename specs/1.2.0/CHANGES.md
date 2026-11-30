# Kennel API 1.2.0

We knocked down a wall and now have proper rooms. Staff need to know where
every dog is.

## Added

- Rooms with numbered cages of size `small`, `medium` or `large`:
  `GET`/`POST /rooms`, `GET`/`DELETE /rooms/{room_id}`.
- `GET /dogs/{dog_id}/location`: which room and cage a dog is in.
- `POST /dogs/{dog_id}/move`: move a checked-in dog to another cage.
- Check-in accepts optional `room_id` and `cage_id`.
- Visits record `room_id` and `cage_id`.

## Changed

- Check-in always places the dog in a cage, automatically if none is
  requested. It fails with `409` when no suitable cage is free. Dogs without
  a known weight only fit large cages.
