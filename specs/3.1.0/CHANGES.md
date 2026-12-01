# Kennel API 3.1.0

We're still invoicing from a spreadsheet.

## Added

- Nightly rates per cage size: `GET /prices`, and `PUT /prices` for
  admins. Amounts are in minor units (cents) with a `currency`.
- `price` on every reservation, fixed when it's booked: the nightly rate,
  the subtotal, the discount and the total.
- Discounts: 10% when the same owner has another animal booked on any of
  the same nights, 15% for stays of 14 nights or more. Only the larger
  applies. The discount rounds half up to a whole cent, once per
  reservation.
- Invoices: `POST /invoices` for one owner and some of their reservations,
  `GET /invoices` and `GET /invoices/{invoice_id}`. Numbers look like
  `2027-000042`: sequential per year, never reused, no gaps. Owners can
  read their own.
- `invoice_id` on reservations.

## Changed

- A reservation on an invoice can't be cancelled (`409 invoiced`).
  Invoices can't be changed or deleted.
- Changing the rates never changes the price of an existing reservation.
- Staff can't change the rates.

## Upgrading

Reservations from before 3.1.0 have no price. They're priced at the
starting rates (small 2500, medium 3500, large 4500, EUR), with the
discounts as of the data when 3.1.0 starts.
