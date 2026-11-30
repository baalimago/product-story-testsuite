# Kennel API 1.0.0

First release of the Kennel API.

## Added

- Dog register: create, read, replace and delete dogs (`/dogs`).
- Check-in and check-out (`/dogs/{dog_id}/check-in`, `/dogs/{dog_id}/check-out`).
- Visit history per dog (`/dogs/{dog_id}/visits`).
- `GET /health` for readiness checks.
