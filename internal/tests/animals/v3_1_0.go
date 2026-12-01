package animals

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 3.1.0: prices and invoices. The rates are global, so every test that
// checks an amount sets them first (tests run one at a time).

const (
	priceRule   = "A reservation's `price` is fixed when it is booked: `subtotal` is the nightly rate of the cage's size times the nights; 10% off when another animal of the same owner has a reservation on any of the same nights, 15% for 14 nights or more, only the larger; `total` is `subtotal` minus the discount, the discount rounded half up to a whole minor unit."
	invoiceRule = "An invoice bills one owner for some of their animals' reservations, one line each in the order given. Its `number` is the year it was issued (UTC) and a six-digit sequence, `2027-000042`: sequential per year from `000001`, never reused, no gaps. A reservation can be on one invoice only, and once invoiced it can't be cancelled (`409 invoiced`)."
	pricedRule  = "Reservations made before 3.1.0 are priced at the starting rates (`small` 2500, `medium` 3500, `large` 4500, `EUR`), with the discounts as the reservations stand when 3.1.0 starts: the 10% applies when another of the owner's animals has a reservation on any of the same nights, whichever was booked first."
)

func setPrices(t *suite.T, currency string, small, medium, large int) {
	r := t.Do("PUT", "/prices", obj{"currency": currency, "small": small, "medium": medium, "large": large})
	t.Status(r, 200)
}

// priceObj is the whole price as the version shows it; 4.0.0 moves
// nightly to the segments.
func priceObj(t *suite.T, currency string, nightly, subtotal, discount, total int) obj {
	p := obj{"currency": currency, "subtotal": subtotal, "discount_percent": discount, "total": total}
	if !t.Version().AtLeast("4.0.0") {
		p["nightly"] = nightly
	}
	return p
}

func price(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", reservationPath(id), nil)
	t.Status(r, 200)
	p, _ := r.Obj(t)["price"].(obj)
	return r, p
}

func checkPrice(t *suite.T, what string, id any, nightly, subtotal, discount, total int) {
	r, p := price(t, id)
	if t.Version().AtLeast("4.0.0") {
		t.Equal(r, what+": nightly (of the first segment)", nightly, placement(t, r.Obj(t))["nightly"])
	} else {
		t.Equal(r, what+": nightly", nightly, p["nightly"])
	}
	t.Equal(r, what+": subtotal", subtotal, p["subtotal"])
	t.Equal(r, what+": discount_percent", discount, p["discount_percent"])
	t.Equal(r, what+": total", total, p["total"])
}

// pricedPair is an owner with a small dog and a small cat, both vaccinated,
// and a room with two small cages for each (dogs and cats apart).
func pricedPair(t *suite.T) (obj, obj, obj, obj, obj) {
	o := createOwner(t, "Payer", phone())
	d := of(t, "dog", o["id"], obj{"weight_kg": 5})
	c := of(t, "cat", o["id"], obj{"weight_kg": 4})
	vaccinate(t, d)
	vaccinate(t, c)
	return o, d, c, createRoom(t, "small", "small", "large"), createRoom(t, "small", "small", "large")
}

func invoice(t *suite.T, owner any, res ...any) (*suite.Resp, obj) {
	r := t.Do("POST", "/invoices", obj{"owner_id": owner, "reservation_ids": res})
	t.Status(r, 201)
	return r, r.Obj(t)
}

func invoiceSeq(t *suite.T, r *suite.Resp, inv obj) int {
	num := fmt.Sprint(inv["number"])
	_, year, i := splitNumber(num)
	t.Require(r, "the invoice number is <year>-<six digits> (from 3.2.0 after the location's code)", i >= 0 && len(num) >= 11, "2027-000042", num)
	t.Equal(r, "the invoice number has this year (UTC)", strconv.Itoa(today().Year()), year)
	return i
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "3.1.0", ID: "upgrade/3.1.0/reservations-priced",
		Title: "Reservations from 3.0.0 are priced at the starting rates, with discounts from the data as it stood",
		Rule:  pricedRule,
		Before: func(t *suite.T) map[string]string {
			_, d, c, dogs, cats := pricedPair(t)
			s := nights(0, 14)
			short := reserveIn(t, d["id"], cage(dogs, 1), stay{s.start.AddDate(0, 0, 2), s.start.AddDate(0, 0, 5)})
			long := reserveIn(t, c["id"], cage(cats, 3), s)
			other := ready(t, "dog", obj{"owner": obj{"name": "Alone", "phone": phone()}, "weight_kg": 20})
			room := createRoom(t, "medium")
			single := reserveIn(t, other["id"], cage(room, 1), nights(0, 1))
			return map[string]string{"short": fmt.Sprint(short["id"]), "long": fmt.Sprint(long["id"]), "single": fmt.Sprint(single["id"])}
		},
		After: func(t *suite.T, s map[string]string) {
			r := t.Do("GET", "/prices", nil)
			t.Status(r, 200)
			t.Equal(r, "the starting rates", obj{"currency": "EUR", "small": 2500, "medium": 3500, "large": 4500}, r.Obj(t))
			checkPrice(t, "3 small nights sharing nights with a sibling's stay", s["short"], 2500, 7500, 10, 6750)
			checkPrice(t, "14 large nights (15% beats the sibling 10%)", s["long"], 4500, 63000, 15, 53550)
			checkPrice(t, "1 medium night, no discount", s["single"], 3500, 3500, 0, 3500)
		},
	})

	suite.Add(
		// ---- prices ------------------------------------------------------------
		suite.Test{
			ID: "v3/prices/roles", Since: "3.1.0",
			Title: "Staff can read the rates but not change them; owners can't read them",
			Rule:  "`staff` may do everything except `DELETE /rooms/{room_id}`, `PUT /prices` and `GET /audit`. Owners may not read the rates.",
			Run: func(t *suite.T) {
				r := t.Do("GET", "/prices", nil)
				t.Status(r, 200)
				cur := r.Obj(t)
				tok, _ := logIn(t, credentials(t)["staff"])
				t.Status(t.DoWith("GET", "/prices", nil, bearer(tok)), 200)
				t.Error(t.DoWith("PUT", "/prices", cur, bearer(tok)), 403, "forbidden")
				_, _, _, own := ownerLogin(t)
				t.Error(t.DoWith("GET", "/prices", nil, bearer(own)), 403, "forbidden")
			},
		},
		suite.Test{
			ID: "v3/prices/invalid", Since: "3.1.0",
			Title: "Rates need a three-letter currency and whole, non-negative amounts",
			Rule:  "`PUT /prices`: `currency` is an ISO 4217 code; amounts are whole minor units, 0 or more (`400 validation_failed`).",
			Run: func(t *suite.T) {
				for _, body := range []obj{
					{"currency": "euro", "small": 1, "medium": 1, "large": 1},
					{"currency": "EUR", "small": -1, "medium": 1, "large": 1},
					{"currency": "EUR", "small": 1.5, "medium": 1, "large": 1},
					{"currency": "EUR", "small": 1, "medium": 1},
				} {
					t.Error(t.Do("PUT", "/prices", body), 400, "validation_failed")
				}
			},
		},
		suite.Test{
			ID: "v3/prices/plain", Since: "3.1.0",
			Title: "A reservation is priced at its cage size's nightly rate times the nights",
			Rule:  priceRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				res := reserveIn(t, d["id"], cage(dogs, 3), nights(0, 3))
				p, _ := res["price"].(obj)
				t.Equal(nil, "POST /reservations returns the price", priceObj(t, "EUR", 3000, 9000, 0, 9000), p)
			},
		},
		suite.Test{
			ID: "v3/prices/sibling-rounding", Since: "3.1.0",
			Title: "A second animal of the same owner on the same nights gets 10% off, rounded half up; the first keeps its price",
			Rule:  priceRule + " The price never changes after booking, not when other reservations come or go.",
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 2345, 3000, 4000)
				_, d, c, dogs, cats := pricedPair(t)
				s := nights(0, 1)
				first := reserveIn(t, d["id"], cage(dogs, 1), s)
				second := reserveIn(t, c["id"], cage(cats, 1), s)
				checkPrice(t, "the first booking", first["id"], 2345, 2345, 0, 2345)
				checkPrice(t, "the sibling's booking (10% of 2345 is 234.5, rounded to 235)", second["id"], 2345, 2345, 10, 2110)
			},
		},
		suite.Test{
			ID: "v3/prices/long-stay", Since: "3.1.0",
			Title: "14 nights or more is 15% off, even when a sibling's stay overlaps",
			Rule:  priceRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, c, dogs, cats := pricedPair(t)
				s := nights(0, 14)
				reserveIn(t, d["id"], cage(dogs, 1), stay{s.start, s.start.AddDate(0, 0, 1)})
				long := reserveIn(t, c["id"], cage(cats, 3), s)
				checkPrice(t, "14 large nights", long["id"], 3000, 42000, 15, 35700)
				short := reserveIn(t, d["id"], cage(dogs, 3), nights(0, 13))
				checkPrice(t, "13 nights, alone", short["id"], 3000, 39000, 0, 39000)
			},
		},
		suite.Test{
			ID: "v3/prices/fixed", Since: "3.1.0",
			Title: "Changing the rates doesn't change existing reservations",
			Rule:  "Changing the rates never changes the price of an existing reservation.",
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				res := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 2))
				setPrices(t, "SEK", 9000, 9000, 9000)
				r, p := price(t, res["id"])
				t.Equal(r, "the price as booked", priceObj(t, "EUR", 1000, 2000, 0, 2000), p)
				res2 := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				checkPrice(t, "a booking after the change", res2["id"], 9000, 9000, 0, 9000)
			},
		},

		// ---- invoices ----------------------------------------------------------
		suite.Test{
			ID: "v3/invoices/create", Since: "3.1.0",
			Title: "POST /invoices bills an owner's reservations, one line each in order, and marks them invoiced",
			Rule:  invoiceRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				o, d, c, dogs, cats := pricedPair(t)
				a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 2))
				b := reserveIn(t, c["id"], cage(cats, 1), nights(0, 3))
				r, inv := invoice(t, o["id"], b["id"], a["id"])
				invoiceSeq(t, r, inv)
				t.Equal(r, "Location header", "/invoices/"+fmt.Sprint(inv["id"]), r.Header.Get("Location"))
				t.Equal(r, "the owner", o["id"], inv["owner_id"])
				t.Equal(r, "the currency", "EUR", inv["currency"])
				t.Equal(r, "the total is the sum of the lines", 5000, inv["total"])
				lines, _ := inv["lines"].([]any)
				t.Require(r, "two lines", len(lines) == 2, "2", show(len(lines)))
				t.Equal(r, "lines in the order given", []any{b["id"], a["id"]}, []any{field(lines[0], "reservation_id"), field(lines[1], "reservation_id")})
				t.Equal(r, "a line's total is its reservation's", 3000, field(lines[0], "total"))
				r2 := t.Do("GET", reservationPath(a["id"]), nil)
				t.Status(r2, 200)
				t.Equal(r2, "the reservation shows its invoice", inv["id"], r2.Obj(t)["invoice_id"])
				r3 := t.Do("GET", "/invoices/"+url.PathEscape(fmt.Sprint(inv["id"])), nil)
				t.Status(r3, 200)
				t.Equal(r3, "GET /invoices/{invoice_id} returns the invoice", inv["number"], r3.Obj(t)["number"])
			},
		},
		suite.Test{
			ID: "v3/invoices/sequential", Since: "3.1.0",
			Title: "Invoice numbers follow each other without gaps, even after a refused invoice",
			Rule:  invoiceRule,
			Run: func(t *suite.T) {
				o, d, _, dogs, _ := pricedPair(t)
				a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				b := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				r1, i1 := invoice(t, o["id"], a["id"])
				t.Error(t.Do("POST", "/invoices", obj{"owner_id": o["id"], "reservation_ids": []any{a["id"]}}), 409, "invoiced")
				r2, i2 := invoice(t, o["id"], b["id"])
				n1, n2 := invoiceSeq(t, r1, i1), invoiceSeq(t, r2, i2)
				t.Equal(r2, "the next invoice has the next number", n1+1, n2)
			},
		},
		suite.Test{
			ID: "v3/invoices/no-cancel", Since: "3.1.0",
			Title: "An invoiced reservation can't be cancelled: 409 invoiced",
			Rule:  invoiceRule,
			Run: func(t *suite.T) {
				o, d, _, dogs, _ := pricedPair(t)
				a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				invoice(t, o["id"], a["id"])
				t.Error(t.Do("DELETE", reservationPath(a["id"]), nil), 409, "invoiced")
			},
		},
		suite.Test{
			ID: "v3/invoices/refusals", Since: "3.1.0",
			Title: "Invoices are refused for empty or repeated lists, unknown owners or reservations, and other owners' reservations, issuing nothing",
			Rule:  "`POST /invoices` errors in order: `400 validation_failed` (empty, over 100, a reservation twice), `422 unknown_owner`, `422 unknown_reservation`, `422 not_owners_reservation`, `409 invoiced`, `409 mixed_currencies`. Nothing is issued when any check fails.",
			Run: func(t *suite.T) {
				o, d, _, dogs, _ := pricedPair(t)
				a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				_, od, _, odogs, _ := pricedPair(t)
				theirs := reserveIn(t, od["id"], cage(odogs, 1), nights(0, 1))
				post := func(owner any, ids ...any) *suite.Resp {
					return t.Do("POST", "/invoices", obj{"owner_id": owner, "reservation_ids": ids})
				}
				t.Error(post(o["id"]), 400, "validation_failed")
				t.Error(post(o["id"], a["id"], a["id"]), 400, "validation_failed")
				t.Error(post("no-such-owner", a["id"]), 422, "unknown_owner")
				t.Error(post(o["id"], a["id"], "no-such-reservation"), 422, "unknown_reservation")
				t.Error(post(o["id"], a["id"], theirs["id"]), 422, "not_owners_reservation")
				r := t.Do("GET", reservationPath(a["id"]), nil)
				t.Status(r, 200)
				t.Equal(r, "nothing was invoiced", nil, r.Obj(t)["invoice_id"])
			},
		},
		suite.Test{
			ID: "v3/invoices/mixed-currencies", Since: "3.1.0",
			Title: "Reservations priced in two currencies can't share an invoice: 409 mixed_currencies",
			Rule:  "`409 mixed_currencies`: the reservations are priced in more than one currency.",
			Run: func(t *suite.T) {
				o, d, _, dogs, _ := pricedPair(t)
				setPrices(t, "EUR", 1000, 2000, 3000)
				a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				setPrices(t, "SEK", 10000, 20000, 30000)
				b := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				setPrices(t, "EUR", 1000, 2000, 3000)
				t.Error(t.Do("POST", "/invoices", obj{"owner_id": o["id"], "reservation_ids": []any{a["id"], b["id"]}}), 409, "mixed_currencies")
			},
		},
		suite.Test{
			ID: "v3/invoices/owner-reads-own", Since: "3.1.0",
			Title: "An owner lists and reads only their own invoices",
			Rule:  "`owner` may read `GET /invoices` (theirs only) and `GET /invoices/{invoice_id}` for theirs; another owner's invoice is `404 not_found`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				o, mine, _, tok := ownerLogin(t)
				vaccinate(t, mine[0])
				res := reserveIn(t, mine[0]["id"], cage(room, 1), nights(0, 1))
				_, own := invoice(t, o["id"], res["id"])
				p, theirs, _, _ := ownerLogin(t)
				vaccinate(t, theirs[0])
				res2 := reserveIn(t, theirs[0]["id"], cage(room, 2), nights(0, 1))
				_, other := invoice(t, p["id"], res2["id"])
				r := t.DoWith("GET", "/invoices?limit=100", nil, bearer(tok))
				t.Status(r, 200)
				items, _ := r.Obj(t)["items"].([]any)
				got := []any{}
				for _, it := range items {
					got = append(got, field(it, "id"))
				}
				t.Equal(r, "the owner's invoices only", []any{own["id"]}, got)
				t.Error(t.DoWith("GET", "/invoices/"+url.PathEscape(fmt.Sprint(other["id"])), nil, bearer(tok)), 404, "not_found")
				t.Error(t.DoWith("POST", "/invoices", obj{"owner_id": o["id"], "reservation_ids": []any{res["id"]}}, bearer(tok)), 403, "forbidden")
			},
		},
		suite.Test{
			ID: "v3/audit/prices-invoice", Since: "3.1.0",
			Title: "Changing the rates and issuing an invoice are audited",
			Rule:  auditRule + " Changing the rates is entity `prices` (`entity_id` `prices`), action `update`; issuing an invoice is entity `invoice`, action `create`.",
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1111, 2222, 3333)
				setPrices(t, "EUR", 1000, 2000, 3000)
				es, last := listAll(t, "/audit", url.Values{"entity": {"prices"}})
				t.Require(last, "price changes are audited", len(es) >= 2, "at least 2 entries", show(len(es)))
				e := es[len(es)-1]
				t.Equal(last, "the latest change's before", 1111, field(e["before"], "small"))
				t.Equal(last, "the latest change's after", 1000, field(e["after"], "small"))
				o, d, _, dogs, _ := pricedPair(t)
				res := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
				_, inv := invoice(t, o["id"], res["id"])
				ies, ilast := audit(t, "invoice", inv["id"])
				t.Equal(ilast, "one create for the invoice", []any{"create"}, actions(ies))
			},
		},
	)
}
