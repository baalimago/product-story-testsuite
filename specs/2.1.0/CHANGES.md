# Kennel API 2.1.0

Not every cat likes dogs, and it turns out the dogs have opinions too.
And the vet weighs cats in grams.

## Added

- `dog_friendly` on cats (defaults to `false`) and `cat_friendly` on dogs
  (`null`, unknown, by default).
- `GET /cats?dog_friendly=...` and `GET /dogs?cat_friendly=...`.
- `weight_g` on cats: the weight in whole grams, from 1 to 120000, or
  `null` when unknown.

## Changed

- **A cat has `weight_g` instead of `weight_kg` and `weight`**, in requests
  and responses, imports included. A cat in a response has no `weight_kg`
  and no `weight` field, and `weight_kg` or `weight` in a request for a cat
  is `400 validation_failed`. Dogs are unchanged, in this API and in `/v1`.
- Cage sizes for cats count 1000 g as 1 kg: up to and including 10000 g
  fits `small`, up to and including 25000 g fits `medium`, anything and
  unknown weight fits `large`.
- A dog and a cat can share a room only if the dog is cat friendly **and**
  the cat is dog friendly. Unknown counts as "no". Placement that breaks
  this is `409 compatibility_conflict`, and automatic placement skips such
  rooms.
- The rule holds for check-ins and moves through `/v1` too. There it is
  `409 heat_conflict`, the only 1.x code for a room-sharing rule.
- `PUT /dogs/{dog_id}` keeps `cat_friendly` when the field is omitted: the
  front desk kept wiping it by accident. `PUT /cats/{cat_id}` without
  `dog_friendly` still resets it to `false`. `PUT /v1/dogs/{dog_id}`
  never touches it, since the 1.x API doesn't know the field.

## Upgrading

Every cat keeps its weight: its `weight_g` is the `weight_kg` it showed in
2.0.0 times 1000 (4.3 becomes 4300), and an unknown weight stays unknown.
