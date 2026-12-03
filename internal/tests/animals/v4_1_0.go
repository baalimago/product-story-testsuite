package animals

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 4.1.0: occupancy and revenue reports. Each test works at a location of
// its own, so the numbers are exactly what it booked.

const (
	occupancyRule = "Occupancy has one item per night from `from` to the night before `to` and per location, ordered by night, then by location `created_at`. For each cage size, `total` is the number of cages of that size in the location's rooms as they are now, and `taken` how many of those hold an animal on that night (from the reservations' segments). At most 366 nights per request."
	revenueRule   = "Revenue has one item per period and location with any amount. `group` is `day` (the default) or `month` (`2027-03`). Only days from `from` to the day before `to` count. `booked` sums the `price.total` of the reservations booked in the period (the UTC date of `created_at`) that still exist, at their location; `invoiced` sums the `total` of the invoices issued in the period. Each is an object from currency to amount, without currencies whose amount would be 0."
	historyRule   = "The reports sum up everything the service has kept, back to its first version."
)

func report(t *suite.T, kind string, q url.Values) (*suite.Resp, []obj) {
	r := t.Do("GET", "/reports/"+kind+"?"+q.Encode(), nil)
	t.Status(r, 200)
	items, _ := r.Obj(t)["items"].([]any)
	out := []obj{}
	for _, it := range items {
		m, _ := it.(obj)
		out = append(out, m)
	}
	return r, out
}

func span(from, to string, loc any) url.Values {
	q := url.Values{"from": {from}, "to": {to}}
	if loc != nil {
		q.Set("location_id", fmt.Sprint(loc))
	}
	return q
}

// sizes is the occupancy of one night: taken/total for small, medium, large.
func sizes(st, sT, mt, mT, lt, lT int) obj {
	return obj{"small": obj{"taken": st, "total": sT}, "medium": obj{"taken": mt, "total": mT}, "large": obj{"taken": lt, "total": lT}}
}

func nightRow(night string, loc any, sz obj) obj {
	out := obj{"date": night, "location_id": loc}
	for k, v := range sz {
		out[k] = v
	}
	return out
}

// site is a location of the test's own, with EUR rates 1000/2000/3000.
func site(t *suite.T) obj {
	loc := createLocation(t)
	t.Status(t.Do("PUT", locationPath(loc["id"])+"/prices", obj{"currency": "EUR", "small": 1000, "medium": 2000, "large": 3000}), 200)
	return loc
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "4.1.0", ID: "upgrade/4.1.0/history-in-reports",
		Title: "Stays, moves and invoices from 4.0.0 are in the reports",
		Rule:  historyRule + " " + occupancyRule + " " + revenueRule,
		Before: func(t *suite.T) map[string]string {
			loc := site(t)
			room := roomAt(t, loc["id"], "small", "large")
			o := createOwner(t, "Before Reports", phone())
			d := of(t, "dog", o["id"], obj{"weight_kg": 5})
			vaccinate(t, d)
			s := nights(0, 2)
			res := reserveIn(t, d["id"], cage(room, 1), s)
			after := moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]})
			_, inv := invoice(t, o["id"], res["id"])
			return map[string]string{"loc": fmt.Sprint(loc["id"]), "from": s.day(0), "to": s.day(2),
				"booked": fmt.Sprint(field(after["price"], "total")), "invoiced": fmt.Sprint(inv["total"]), "issued": fmt.Sprint(inv["issued_on"]),
				"day": dayOf(res["created_at"])}
		},
		After: func(t *suite.T, s map[string]string) {
			r, rows := report(t, "occupancy", span(s["from"], s["to"], s["loc"]))
			t.Equal(r, "the first night in the small cage, the second in the large one", []obj{
				nightRow(s["from"], s["loc"], sizes(1, 1, 0, 0, 0, 1)),
				nightRow(date(day(s["from"]+"T00:00:00Z").AddDate(0, 0, 1)), s["loc"], sizes(0, 1, 0, 0, 1, 1)),
			}, rows)
			t.Equal(nil, "booked and invoiced on the same day", s["day"], s["issued"])
			r2, rev := report(t, "revenue", span(s["day"], date(day(s["day"]+"T00:00:00Z").AddDate(0, 0, 1)), s["loc"]))
			t.Equal(r2, "the day's booked and invoiced amounts", []obj{{"period": s["day"], "location_id": s["loc"],
				"booked": obj{"EUR": s["booked"]}, "invoiced": obj{"EUR": s["invoiced"]}}}, numbers(rev))
		},
	})

	suite.Add(
		suite.Test{
			ID: "v4/reports/occupancy", Since: "4.1.0",
			Title: "Occupancy counts cages taken and in total per night and size at a location",
			Rule:  occupancyRule,
			Run: func(t *suite.T) {
				loc := site(t)
				room := roomAt(t, loc["id"], "small", "small", "large")
				roomAt(t, loc["id"], "medium")
				s := nights(0, 3)
				reserveIn(t, ready(t, "dog", obj{"weight_kg": 5})["id"], cage(room, 1), stay{s.start, s.start.AddDate(0, 0, 2)})
				reserveIn(t, ready(t, "dog", obj{"weight_kg": 30})["id"], cage(room, 3), stay{s.start.AddDate(0, 0, 1), s.end})
				r, rows := report(t, "occupancy", span(s.day(0), s.day(3), loc["id"]))
				t.Equal(r, "three nights", []obj{
					nightRow(s.day(0), loc["id"], sizes(1, 2, 0, 1, 0, 1)),
					nightRow(s.day(1), loc["id"], sizes(1, 2, 0, 1, 1, 1)),
					nightRow(s.day(2), loc["id"], sizes(0, 2, 0, 1, 1, 1)),
				}, rows)
			},
		},
		suite.Test{
			ID: "v4/reports/occupancy-segments", Since: "4.1.0",
			Title: "Occupancy follows a moved stay into its new cage",
			Rule:  occupancyRule,
			Run: func(t *suite.T) {
				loc := site(t)
				room := roomAt(t, loc["id"], "small", "large")
				s := nights(0, 2)
				res := reserveIn(t, ready(t, "dog", obj{"weight_kg": 5})["id"], cage(room, 1), s)
				moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]})
				r, rows := report(t, "occupancy", span(s.day(0), s.day(2), loc["id"]))
				t.Equal(r, "small on the first night, large on the second", []obj{
					nightRow(s.day(0), loc["id"], sizes(1, 1, 0, 0, 0, 1)),
					nightRow(s.day(1), loc["id"], sizes(0, 1, 0, 0, 1, 1)),
				}, rows)
			},
		},
		suite.Test{
			ID: "v4/reports/occupancy-every-location", Since: "4.1.0",
			Title: "Without location_id, every location has an item for every night, oldest location first",
			Rule:  occupancyRule,
			Run: func(t *suite.T) {
				site(t)
				r := t.Do("GET", "/locations", nil)
				t.Status(r, 200)
				var locs []any
				for _, l := range r.Arr(t) {
					locs = append(locs, field(l, "id"))
				}
				s := nights(0, 2)
				r2, rows := report(t, "occupancy", span(s.day(0), s.day(2), nil))
				var got, want []any
				for _, n := range []string{s.day(0), s.day(1)} {
					for _, l := range locs {
						want = append(want, n+" "+fmt.Sprint(l))
					}
				}
				for _, row := range rows {
					got = append(got, fmt.Sprint(row["date"])+" "+fmt.Sprint(row["location_id"]))
				}
				t.Equal(r2, "night by night, each location in the order GET /locations lists them", want, got)
			},
		},
		suite.Test{
			ID: "v4/reports/bad-ranges", Since: "4.1.0",
			Title: "A report needs from before to, at most 366 nights of occupancy, and a location that exists",
			Rule:  occupancyRule + " `location_id` limits a report to one location (`422 unknown_location` if there is none).",
			Run: func(t *suite.T) {
				s := nights(0, 367)
				t.Error(t.Do("GET", "/reports/occupancy?"+span(s.day(0), s.day(367), nil).Encode(), nil), 400, "validation_failed")
				t.Status(t.Do("GET", "/reports/occupancy?"+span(s.day(0), s.day(366), nil).Encode(), nil), 200)
				t.Error(t.Do("GET", "/reports/occupancy?"+span(s.day(1), s.day(1), nil).Encode(), nil), 400, "validation_failed")
				t.Error(t.Do("GET", "/reports/revenue?"+url.Values{"to": {s.day(1)}}.Encode(), nil), 400, "validation_failed")
				t.Error(t.Do("GET", "/reports/revenue?"+span(s.day(0), s.day(1), nil).Encode()+"&group=week", nil), 400, "validation_failed")
				t.Error(t.Do("GET", "/reports/revenue?"+span(s.day(0), s.day(1), "no-such-location").Encode(), nil), 422, "unknown_location")
			},
		},
		suite.Test{
			ID: "v4/reports/revenue-booked", Since: "4.1.0",
			Title: "Revenue sums what was booked today at a location, by day and by month; cancelled stays drop out",
			Rule:  revenueRule,
			Run: func(t *suite.T) {
				loc := site(t)
				room := roomAt(t, loc["id"], "small", "large")
				a := reserveIn(t, ready(t, "dog", obj{"weight_kg": 5, "owner": obj{"name": "One", "phone": phone()}})["id"], cage(room, 1), nights(0, 2))
				reserveIn(t, ready(t, "dog", obj{"weight_kg": 30, "owner": obj{"name": "Two", "phone": phone()}})["id"], cage(room, 2), nights(0, 1))
				gone := reserveIn(t, ready(t, "dog", obj{"weight_kg": 30, "owner": obj{"name": "Three", "phone": phone()}})["id"], cage(room, 2), nights(0, 3))
				t.Status(t.Do("DELETE", reservationPath(gone["id"]), nil), 204)
				d := dayOf(a["created_at"])
				next := date(day(d+"T00:00:00Z").AddDate(0, 0, 1))
				r, rows := report(t, "revenue", span(d, next, loc["id"]))
				t.Equal(r, "2 small nights and 1 large night, nothing invoiced", []obj{{"period": d, "location_id": loc["id"], "booked": obj{"EUR": "5000"}, "invoiced": obj{}}}, numbers(rows))
				q := span(d, next, loc["id"])
				q.Set("group", "month")
				r2, months := report(t, "revenue", q)
				t.Equal(r2, "the same by month", []obj{{"period": d[:min(7, len(d))], "location_id": loc["id"], "booked": obj{"EUR": "5000"}, "invoiced": obj{}}}, numbers(months))
				r3, later := report(t, "revenue", span(next, date(day(next+"T00:00:00Z").AddDate(0, 0, 1)), loc["id"]))
				t.Equal(r3, "nothing the day after", 0, len(later))
			},
		},
		suite.Test{
			ID: "v4/reports/revenue-invoiced", Since: "4.1.0",
			Title: "Revenue counts an invoice on the day it was issued",
			Rule:  revenueRule,
			Run: func(t *suite.T) {
				loc := site(t)
				room := roomAt(t, loc["id"], "small")
				o := createOwner(t, "Report Payer", phone())
				dog := of(t, "dog", o["id"], obj{"weight_kg": 5})
				vaccinate(t, dog)
				res := reserveIn(t, dog["id"], cage(room, 1), nights(0, 3))
				_, inv := invoice(t, o["id"], res["id"])
				d := fmt.Sprint(inv["issued_on"])
				r, rows := report(t, "revenue", span(d, date(day(d+"T00:00:00Z").AddDate(0, 0, 1)), loc["id"]))
				t.Equal(r, "3000 booked and 3000 invoiced", []obj{{"period": d, "location_id": loc["id"], "booked": obj{"EUR": "3000"}, "invoiced": obj{"EUR": "3000"}}}, numbers(rows))
			},
		},
		suite.Test{
			ID: "v4/reports/revenue-currencies", Since: "4.1.0",
			Title: "Revenue keeps each currency apart",
			Rule:  revenueRule,
			Run: func(t *suite.T) {
				loc := site(t)
				room := roomAt(t, loc["id"], "small")
				a := reserveIn(t, ready(t, "dog", obj{"weight_kg": 5, "owner": obj{"name": "Euro", "phone": phone()}})["id"], cage(room, 1), nights(0, 1))
				t.Status(t.Do("PUT", locationPath(loc["id"])+"/prices", obj{"currency": "SEK", "small": 12000, "medium": 1, "large": 1}), 200)
				reserveIn(t, ready(t, "dog", obj{"weight_kg": 5, "owner": obj{"name": "Krona", "phone": phone()}})["id"], cage(room, 1), nights(0, 1))
				d := dayOf(a["created_at"])
				r, rows := report(t, "revenue", span(d, date(day(d+"T00:00:00Z").AddDate(0, 0, 1)), loc["id"]))
				t.Equal(r, "EUR and SEK side by side", []obj{{"period": d, "location_id": loc["id"], "booked": obj{"EUR": "1000", "SEK": "12000"}, "invoiced": obj{}}}, numbers(rows))
			},
		},
		suite.Test{
			ID: "v4/reports/admins-only", Since: "4.1.0",
			Title: "Staff and owners can't read the reports",
			Rule:  "`staff` may do everything except deleting rooms, changing rates and locations, reading the audit log and the reports. `owner` may only read their own records.",
			Run: func(t *suite.T) {
				s := nights(0, 1)
				q := span(s.day(0), s.day(1), nil).Encode()
				staff, _ := logIn(t, credentials(t)["staff"])
				_, _, _, owner := ownerLogin(t)
				for _, tok := range []string{staff, owner} {
					t.Error(t.DoWith("GET", "/reports/occupancy?"+q, nil, bearer(tok)), 403, "forbidden")
					t.Error(t.DoWith("GET", "/reports/revenue?"+q, nil, bearer(tok)), 403, "forbidden")
				}
			},
		},
	)
}

// numbers prints the amounts of revenue rows as strings, so a test can
// compare them with what it wrote down in a migration.
func numbers(rows []obj) []obj {
	out := []obj{}
	for _, r := range rows {
		c := obj{}
		for k, v := range r {
			c[k] = v
		}
		for _, k := range []string{"booked", "invoiced"} {
			m := obj{}
			am, _ := r[k].(obj)
			for cur, n := range am {
				m[cur] = fmt.Sprint(n)
			}
			c[k] = m
		}
		out = append(out, c)
	}
	return out
}

// dayOf is the date part of a timestamp.
func dayOf(ts any) string {
	s := fmt.Sprint(ts)
	if len(s) < 10 {
		return s
	}
	return s[:10]
}
