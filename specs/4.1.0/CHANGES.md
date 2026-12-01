# Kennel API 4.1.0

The owners want to know whether the second location was a good idea.

## Added

- `GET /reports/occupancy?from=&to=`: per night and location, how many
  cages of each size are taken and how many there are. At most 366 nights
  per request.
- `GET /reports/revenue?from=&to=&group=day|month`: per day or month and
  location, the amounts booked (reservations by the day they were booked)
  and invoiced (invoices by the day they were issued), per currency.
- Both filter by `location_id` and are for admins only.

## Performance

The reports run over all the history the service has kept, back to 1.0.0.
They are part of the load test and must answer as fast as any other
request.
