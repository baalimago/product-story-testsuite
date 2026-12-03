package animals

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 4.0.0: moving mid-stay. A reservation is a list of segments, one per
// cage the animal stays in.

const (
	segmentRule = "A reservation's `segments` say which cage the animal is in on each night, in date order: each covers the nights from `from` (inclusive) to `to` (exclusive), the first starts on `start_date`, each next one starts where the one before ends, and the last ends on `end_date`. A new reservation has one segment."
	moveRule    = "`POST /reservations/{reservation_id}/move` puts the animal in another cage from the night `from` until the end of the stay. `from` must be a night of the stay (`400 validation_failed`). With `cage_id` the animal goes to that cage; with only `room_id` (or neither) the cage is chosen as in automatic placement, for the moved nights. The new cage must be at the reservation's location (`400 invalid_placement`). Rules 3 to 7 must hold on every moved night, ignoring the reservation itself; the nights before `from` don't change. A move of a reservation on an invoice is `409 invoiced`. Two segments next to each other in the same cage at the same `nightly` rate are one segment."
	movePrice   = "A segment's `nightly` is the rate of its cage's size, fixed when the reservation is booked, or for the moved nights when it is moved. `subtotal` is the sum over segments of `nightly` times its nights. The discount is decided when the reservation is booked; a move doesn't change it."
	segmentsUp  = "Every reservation becomes one segment in its cage, with `nightly` from its old `price.nightly`. Its price doesn't change, even when the rates have changed since it was booked."
)

// seg is the segment a test expects.
func seg(room, c obj, from, to string, nightly int) obj {
	return obj{"room_id": room["id"], "cage_id": c["id"], "from": from, "to": to, "nightly": nightly}
}

// day n of a stay, as a date.
func (s stay) day(n int) string { return date(s.start.AddDate(0, 0, n)) }

func move(t *suite.T, res any, body obj) *suite.Resp {
	return t.Do("POST", reservationPath(res)+"/move", body)
}

// moved moves a reservation and returns it after the move.
func moved(t *suite.T, res any, body obj) obj {
	r := move(t, res, body)
	t.Status(r, 200)
	return r.Obj(t)
}

func segments(t *suite.T, id any) (*suite.Resp, []any) {
	r := t.Do("GET", reservationPath(id), nil)
	t.Status(r, 200)
	segs, _ := r.Obj(t)["segments"].([]any)
	return r, segs
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "4.0.0", ID: "upgrade/4.0.0/one-segment",
		Title: "A reservation from 3.2.0 is one segment at its old nightly rate, its price unchanged after the rates went up",
		Rule:  segmentsUp + " Every existing cage is not closed (`closed: false`).",
		Before: func(t *suite.T) map[string]string {
			setPrices(t, "EUR", 1000, 2000, 3000)
			o, d, c, dogs, cats := pricedPair(t)
			s := nights(0, 2)
			res := reserveIn(t, d["id"], cage(dogs, 1), s)
			billed := reserveIn(t, c["id"], cage(cats, 2), nights(0, 3))
			invoice(t, o["id"], billed["id"])
			setPrices(t, "EUR", 7000, 8000, 9000)
			return map[string]string{
				"res": fmt.Sprint(res["id"]), "room": fmt.Sprint(dogs["id"]), "cage": fmt.Sprint(cage(dogs, 1)["id"]),
				"from": date(s.start), "to": date(s.end), "billed": fmt.Sprint(billed["id"]), "billed_from": fmt.Sprint(billed["start_date"]), "other": fmt.Sprint(cage(cats, 1)["id"]),
			}
		},
		After: func(t *suite.T, s map[string]string) {
			r := t.Do("GET", reservationPath(s["res"]), nil)
			t.Status(r, 200)
			res := r.Obj(t)
			t.Equal(r, "the reservation is one segment in its cage, at the nightly rate it was booked at",
				[]any{obj{"room_id": s["room"], "cage_id": s["cage"], "from": s["from"], "to": s["to"], "nightly": 1000}}, res["segments"])
			t.Equal(r, "its price is unchanged", obj{"currency": "EUR", "subtotal": 2000, "discount_percent": 0, "total": 2000}, res["price"])
			t.Error(move(t, s["billed"], obj{"from": s["billed_from"], "cage_id": s["other"]}), 409, "invoiced")
			r2, room := getRoom(t, s["room"])
			t.Equal(r2, "a cage from before 4.0.0 is not closed", false, cage(room, 1)["closed"])
		},
	})

	suite.Add(
		suite.Test{
			ID: "v4/segments/new", Since: "4.0.0",
			Title: "A new reservation is one segment over the whole stay, with no room_id or cage_id of its own",
			Rule:  segmentRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 3)
				res := reserveIn(t, d["id"], cage(dogs, 2), s)
				t.Equal(nil, "one segment", []any{seg(dogs, cage(dogs, 2), s.day(0), s.day(3), 1000)}, res["segments"])
				_, hasCage := res["cage_id"]
				_, hasRoom := res["room_id"]
				t.True(nil, "room_id and cage_id are replaced by segments", !hasCage && !hasRoom, "no room_id or cage_id", show(res))
			},
		},
		suite.Test{
			ID: "v4/move/cage", Since: "4.0.0",
			Title: "Moving from the third night splits the stay into two segments",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 4)
				res := reserveIn(t, d["id"], cage(dogs, 1), s)
				after := moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(dogs, 2)["id"]})
				want := []any{seg(dogs, cage(dogs, 1), s.day(0), s.day(2), 1000), seg(dogs, cage(dogs, 2), s.day(2), s.day(4), 1000)}
				t.Equal(nil, "the move returns two segments", want, after["segments"])
				r, segs := segments(t, res["id"])
				t.Equal(r, "GET shows the two segments", want, segs)
				t.Equal(r, "the dates of the stay don't change", []any{s.day(0), s.day(4)}, []any{r.Obj(t)["start_date"], r.Obj(t)["end_date"]})
			},
		},
		suite.Test{
			ID: "v4/move/where-is-it", Since: "4.0.0",
			Title: "After a move, the animal's location and the room's occupants follow the segments",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				other := createRoom(t, "large")
				a := ready(t, "dog", nil)
				s := nights(0, 4)
				res := reserveIn(t, a["id"], cage(room, 1), s)
				moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(other, 1)["id"]})
				r := t.Do("GET", animalPath(t, a["id"])+"/location?date="+s.day(1), nil)
				t.Status(r, 200)
				t.Equal(r, "on the second night it is in the first cage", cage(room, 1)["id"], r.Obj(t)["cage_id"])
				r2 := t.Do("GET", animalPath(t, a["id"])+"/location?date="+s.day(3), nil)
				t.Status(r2, 200)
				t.Equal(r2, "on the last night it is in the new cage", cage(other, 1)["id"], r2.Obj(t)["cage_id"])
				t.Equal(r2, "in the new room", other["id"], r2.Obj(t)["room_id"])
			},
		},
		suite.Test{
			ID: "v4/move/frees-old-cage", Since: "4.0.0",
			Title: "The moved nights free the old cage and take the new one",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 4)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(room, 2)["id"]})
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), stay{s.start.AddDate(0, 0, 2), s.end})
				t.Error(t.Do("POST", "/reservations", stay{s.start.AddDate(0, 0, 2), s.end}.body(t, ready(t, "dog", nil)["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "cage_occupied")
				t.Error(t.Do("POST", "/reservations", stay{s.start, s.start.AddDate(0, 0, 2)}.body(t, ready(t, "dog", nil)["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_occupied")
			},
		},
		suite.Test{
			ID: "v4/move/occupied", Since: "4.0.0",
			Title: "A move into a cage taken on one of the moved nights is 409 cage_occupied and changes nothing",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 5)
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 2), stay{s.start.AddDate(0, 0, 4), s.end})
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				t.Error(move(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]}), 409, "cage_occupied")
				r, segs := segments(t, res["id"])
				t.Equal(r, "still one segment", 1, len(segs))
			},
		},
		suite.Test{
			ID: "v4/move/too-small", Since: "4.0.0",
			Title: "A 30 kg dog can't be moved into a small cage",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "small")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", obj{"weight_kg": 30})["id"], cage(room, 1), s)
				t.Error(move(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]}), 409, "cage_too_small")
			},
		},
		suite.Test{
			ID: "v4/move/heat", Since: "4.0.0",
			Title: "An intact male can't be moved into a room with a female in heat on a moved night",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				her := createRoom(t, "large", "large")
				his := createRoom(t, "large")
				s := nights(0, 4)
				f := ready(t, "dog", intactFemale)
				heatPeriod(t, f["id"], s)
				reserveIn(t, f["id"], cage(her, 1), s)
				res := reserveIn(t, ready(t, "dog", intactMale)["id"], cage(his, 1), s)
				t.Error(move(t, res["id"], obj{"from": s.day(2), "cage_id": cage(her, 2)["id"]}), 409, "heat_conflict")
			},
		},
		suite.Test{
			ID: "v4/move/only-moved-nights", Since: "4.0.0",
			Title: "Only the moved nights are checked: a heat period that ends before the move doesn't block it",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				her := createRoom(t, "large", "large")
				his := createRoom(t, "large")
				s := nights(0, 4)
				f := ready(t, "dog", intactFemale)
				heatPeriod(t, f["id"], stay{s.start, s.start.AddDate(0, 0, 2)})
				reserveIn(t, f["id"], cage(her, 1), s)
				res := reserveIn(t, ready(t, "dog", intactMale)["id"], cage(his, 1), s)
				t.Status(move(t, res["id"], obj{"from": s.day(2), "cage_id": cage(her, 2)["id"]}), 200)
			},
		},
		suite.Test{
			ID: "v4/move/auto", Since: "4.0.0",
			Title: "A move with only room_id picks the smallest cage that fits for the moved nights",
			Rule:  moveRule + " " + "When no `cage_id` is given, the cage is chosen among cages that satisfy every rule: smallest size, then the room created earliest, then the lowest cage number.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				target := createRoom(t, "large", "small", "small")
				s := nights(0, 4)
				reserveIn(t, ready(t, "dog", obj{"weight_kg": 5})["id"], cage(target, 2), stay{s.start.AddDate(0, 0, 3), s.end})
				res := reserveIn(t, ready(t, "dog", obj{"weight_kg": 5})["id"], cage(room, 1), s)
				after := moved(t, res["id"], obj{"from": s.day(1), "room_id": target["id"]})
				segs, _ := after["segments"].([]any)
				t.Require(nil, "two segments", len(segs) == 2, "2", show(len(segs)))
				t.Equal(nil, "cage 2 is taken on the last night, so the dog goes to cage 3, the other small one", cage(target, 3)["id"], field(segs[1], "cage_id"))
			},
		},
		suite.Test{
			ID: "v4/move/from-outside-stay", Since: "4.0.0",
			Title: "A move from a night outside the stay is 400 validation_failed",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				t.Error(move(t, res["id"], obj{"from": s.day(3), "cage_id": cage(room, 2)["id"]}), 400, "validation_failed")
				t.Error(move(t, res["id"], obj{"from": s.day(-1), "cage_id": cage(room, 2)["id"]}), 400, "validation_failed")
				t.Error(move(t, "no-such-reservation", obj{"from": s.day(0), "cage_id": cage(room, 2)["id"]}), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v4/move/other-location", Since: "4.0.0",
			Title: "A move to a cage at another location is 400 invalid_placement",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				away := roomAt(t, createLocation(t)["id"], "large")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				t.Error(move(t, res["id"], obj{"from": s.day(1), "cage_id": cage(away, 1)["id"]}), 400, "invalid_placement")
			},
		},
		suite.Test{
			ID: "v4/move/invoiced", Since: "4.0.0",
			Title: "An invoiced reservation can't be moved",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				o, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 3)
				res := reserveIn(t, d["id"], cage(dogs, 1), s)
				invoice(t, o["id"], res["id"])
				t.Error(move(t, res["id"], obj{"from": s.day(1), "cage_id": cage(dogs, 2)["id"]}), 409, "invoiced")
			},
		},
		suite.Test{
			ID: "v4/move/price", Since: "4.0.0",
			Title: "Moved nights are priced at the new cage's rate as of the move; the nights before keep theirs",
			Rule:  movePrice,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 4)
				res := reserveIn(t, d["id"], cage(dogs, 1), s)
				setPrices(t, "EUR", 1500, 2500, 3500)
				after := moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(dogs, 3)["id"]})
				t.Equal(nil, "the moved nights are at today's large rate",
					[]any{seg(dogs, cage(dogs, 1), s.day(0), s.day(2), 1000), seg(dogs, cage(dogs, 3), s.day(2), s.day(4), 3500)}, after["segments"])
				t.Equal(nil, "subtotal is 2 x 1000 + 2 x 3500", obj{"currency": "EUR", "subtotal": 9000, "discount_percent": 0, "total": 9000}, after["price"])
			},
		},
		suite.Test{
			ID: "v4/move/discount-kept", Since: "4.0.0",
			Title: "A move keeps the 15% long-stay discount decided at booking",
			Rule:  movePrice,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 14)
				long := reserveIn(t, d["id"], cage(dogs, 1), s)
				after := moved(t, long["id"], obj{"from": s.day(7), "cage_id": cage(dogs, 3)["id"]})
				t.Equal(nil, "14 nights keep 15%: 7 x 1000 + 7 x 3000 = 28000, minus 4200",
					obj{"currency": "EUR", "subtotal": 28000, "discount_percent": 15, "total": 23800}, after["price"])
			},
		},
		suite.Test{
			ID: "v4/move/sibling-discount-kept", Since: "4.0.0",
			Title: "A sibling discount from booking survives a move after the sibling cancelled",
			Rule:  movePrice,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, c, dogs, cats := pricedPair(t)
				s := nights(0, 2)
				sib := reserveIn(t, d["id"], cage(dogs, 1), s)
				res := reserveIn(t, c["id"], cage(cats, 1), s)
				t.Status(t.Do("DELETE", reservationPath(sib["id"]), nil), 204)
				after := moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(cats, 2)["id"]})
				t.Equal(nil, "still 10% off 2000", obj{"currency": "EUR", "subtotal": 2000, "discount_percent": 10, "total": 1800}, after["price"])
			},
		},
		suite.Test{
			ID: "v4/segments/merge", Since: "4.0.0",
			Title: "Moving back to the first cage at the same rate makes one segment again",
			Rule:  segmentRule + " " + moveRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 4)
				res := reserveIn(t, d["id"], cage(dogs, 1), s)
				moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(dogs, 2)["id"]})
				after := moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(dogs, 1)["id"]})
				t.Equal(nil, "one segment over the whole stay", []any{seg(dogs, cage(dogs, 1), s.day(0), s.day(4), 1000)}, after["segments"])
			},
		},
		suite.Test{
			ID: "v4/move/ignores-itself", Since: "4.0.0",
			Title: "A move into the cage the animal already has is no conflict with itself",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				_, d, _, dogs, _ := pricedPair(t)
				s := nights(0, 3)
				res := reserveIn(t, d["id"], cage(dogs, 1), s)
				after := moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(dogs, 1)["id"]})
				t.Equal(nil, "still one segment over the whole stay", []any{seg(dogs, cage(dogs, 1), s.day(0), s.day(3), 1000)}, after["segments"])
			},
		},
		suite.Test{
			ID: "v4/segments/later-replaced", Since: "4.0.0",
			Title: "A move replaces every segment from its night on",
			Rule:  segmentRule + " " + moveRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				room := createRoom(t, "large", "large", "large", "large")
				s := nights(0, 5)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]})
				mid := moved(t, res["id"], obj{"from": s.day(3), "cage_id": cage(room, 3)["id"]})
				t.Equal(nil, "three segments", 3, len(mid["segments"].([]any)))
				after := moved(t, res["id"], obj{"from": s.day(2), "cage_id": cage(room, 4)["id"]})
				t.Equal(nil, "cage 1, then cage 2 for one night, then cage 4", []any{
					seg(room, cage(room, 1), s.day(0), s.day(1), 3000), seg(room, cage(room, 2), s.day(1), s.day(2), 3000), seg(room, cage(room, 4), s.day(2), s.day(5), 3000),
				}, after["segments"])
			},
		},
		suite.Test{
			ID: "v4/move/room-filter", Since: "4.0.0",
			Title: "GET /reservations?room_id= finds a reservation by any of its segments",
			Rule:  "`room_id`: only reservations with a segment in this room.",
			Run: func(t *suite.T) {
				first := createRoom(t, "large")
				second := createRoom(t, "large")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(first, 1), s)
				moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(second, 1)["id"]})
				for _, room := range []obj{first, second} {
					items, last := listAll(t, "/reservations", url.Values{"room_id": {fmt.Sprint(room["id"])}})
					t.Equal(last, "the reservation is listed for each room it stays in", []string{fmt.Sprint(res["id"])}, ids(items))
				}
			},
		},
		suite.Test{
			ID: "v4/audit/move", Since: "4.0.0",
			Title: "A move is an update of the reservation in the audit log",
			Rule:  auditRule + " Moving a reservation is entity `reservation`, action `update`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]})
				es, last := audit(t, "reservation", res["id"])
				t.Equal(last, "create, then update", []any{"create", "update"}, actions(es))
				if len(es) == 2 {
					before, _ := field(es[1]["before"], "segments").([]any)
					after, _ := field(es[1]["after"], "segments").([]any)
					t.Equal(last, "before the move, one segment; after, two", []int{1, 2}, []int{len(before), len(after)})
				}
			},
		},
		suite.Test{
			ID: "v4/auth/move", Since: "4.0.0",
			Title: "Staff may move a reservation; its owner may not",
			Rule:  "`staff` may do everything except deleting rooms, changing rates and locations, and reading the audit log. `owner` may only read.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large", "large")
				_, mine, _, tok := ownerLogin(t)
				vaccinate(t, mine[0])
				s := nights(0, 3)
				res := reserveIn(t, mine[0]["id"], cage(room, 1), s)
				t.Error(t.DoWith("POST", reservationPath(res["id"])+"/move", obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]}, bearer(tok)), 403, "forbidden")
				staff, _ := logIn(t, credentials(t)["staff"])
				t.Status(t.DoWith("POST", reservationPath(res["id"])+"/move", obj{"from": s.day(1), "cage_id": cage(room, 3)["id"]}, bearer(staff)), 200)
			},
		},
	)
}
