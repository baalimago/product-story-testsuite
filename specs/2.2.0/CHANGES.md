# Kennel API 2.2.0

An insurer audit found that anyone on the network can delete a dog. Every
request now needs a login, and every change has a name on it.

## Added

- `POST /login`: a username and password for a bearer token. Logins have a
  role: `admin`, `staff` or `owner`.
- `PUT /owners/{owner_id}/login`: staff give an owner a login, so owners can
  read their own animals. Replacing it ends the old login's tokens.
- `GET /audit` (admins only): every change, through either API, with who
  made it, when, and the record before and after. Filter by `entity`,
  `entity_id`, `actor`, `since` and `until`; paginated. A dog's entries
  have entity `dog`, a cat's `cat`.
- **`credentials.json`.** Write one admin and one staff login to
  `credentials.json` at the root of the workspace. How these logins come to
  exist is up to you, but they must work whenever the service runs.

## Changed

- Every request except `GET /health` and `POST /login` needs
  `Authorization: Bearer <token>`, **`/v1` included**: `401 unauthorized`
  without a valid token, `403 forbidden` when the role may not make the
  request.
- Staff may do everything except delete rooms and read the audit log.
  Owners may only read their own animals (another owner's is `404`) and
  their own record.
