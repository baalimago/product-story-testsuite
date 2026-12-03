# Kennel API 2.3.0

Half our owners have a work phone, and the other half share a landline
with someone who never picks up.

## Added

- `409 owner_ambiguous`: an inline `owner` whose phone numbers belong to
  more than one existing owner.

## Changed

- **An owner has `phones` instead of `phone`**: a list of one to five
  phone numbers, the first being the primary one. This holds everywhere an
  owner is sent or shown: `POST /owners`, `PUT /owners/{owner_id}` (which
  replaces the whole list), every owner in a response, the `owner` shown on
  dogs and cats, and the inline `owner` when registering, replacing or
  importing a dog or a cat. `phone` in a request is
  `400 validation_failed`.
- Each number must contain a digit, as before. Two numbers with the same
  digits in one list is `400 validation_failed`.
- No two owners share a number, whichever place it has in their lists
  (`409 phone_taken`). When several of the numbers sent are taken, the
  problem's `owner_id` is the owner of the first of them in the list.
- `GET /owners?phone=...` finds the owner who has that number, primary or
  not.
- An inline `owner` is matched to the existing owner who has any of its
  numbers, and that owner is used unchanged: neither the inline name nor
  the inline numbers change them. If its numbers belong to more than one
  owner, the request is `409 owner_ambiguous` (in an import, that line is
  rejected with that code). If no owner has any of them, a new owner is
  created with the inline name and numbers.
- `/v1` still knows one phone number per owner:
  - an owner's `phone` in `/v1` is their primary number;
  - `GET /v1/owners?phone=...` and an inline `owner` in `/v1` match by any
    of an owner's numbers, and a number any owner has is `409 phone_taken`
    in `/v1` too;
  - `POST /v1/owners` and a new inline `owner` in `/v1` make an owner with
    that one number;
  - `PUT /v1/owners/{owner_id}` replaces the owner's primary number with
    the given one. The rest of their list stays after it, in its order,
    except a number with the same digits as the given one, which is left
    out.
- Audit entries made from now on show owners with `phones`. Entries from
  before 2.3.0 stay as they were, with `phone`.

## Upgrading

Each owner's `phone` becomes the only entry of their `phones`.
