# Kennel API 2.2.0

It turns out the dogs have opinions too.

## Added

- `cat_friendly` on dogs. `null` means we don't know yet, and is the
  default.
- `GET /animals?cat_friendly=...`.

## Changed

- A dog and a cat can share a room only if the dog is cat friendly **and**
  the cat is dog friendly. Unknown counts as "no".
- `PUT /animals/{animal_id}` no longer clears a dog's `cat_friendly` when
  the field is omitted. The front desk kept wiping it by accident.
