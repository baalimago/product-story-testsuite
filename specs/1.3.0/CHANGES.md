# Kennel API 1.3.0

A partner integration asked for "a clean, human-friendly weight field".

## Added

- `weight` on dogs, a string such as `"12.5kg"` or `"27 lb"`. It is another
  view of the same value as `weight_kg`; send either or both.

## Changed

- Responses always include both `weight` and `weight_kg`. `weight` is
  always given in kg.
- Sending both fields with different values is rejected with
  `422 weight_mismatch`.
