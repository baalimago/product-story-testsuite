# Kennel API 2.1.0

Not every cat likes dogs, and it turns out the dogs have opinions too.

## Added

- `dog_friendly` on cats (defaults to `false`) and `cat_friendly` on dogs
  (`null`, unknown, by default).
- `GET /animals?dog_friendly=...` and `GET /animals?cat_friendly=...`.

## Changed

- A dog and a cat can share a room only if the dog is cat friendly **and**
  the cat is dog friendly. Unknown counts as "no". Placement that breaks
  this is `409 compatibility_conflict`, and automatic placement skips such
  rooms.
- The rule holds for check-ins and moves through `/v1` too. There it is
  `409 heat_conflict`, the only 1.x code for a room-sharing rule.
- `PUT /animals/{animal_id}` keeps a dog's `cat_friendly` when the field is
  omitted: the front desk kept wiping it by accident. `PUT /v1/dogs/{dog_id}`
  never touches it, since the 1.x API doesn't know the field.
