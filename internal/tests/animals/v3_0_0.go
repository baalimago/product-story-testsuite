package animals

import (
	"fmt"
	"net/url"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	datesRule = "A reservation covers the nights from `start_date` (inclusive) to `end_date` (exclusive). `end_date` must be after `start_date` and at most 30 nights later. Two reservations overlap when they share at least one night."
	rulesRule = "A reservation is valid only if every rule holds on every night it covers, against every other reservation for the same room on that night."
	vaccRule3 = "For each vaccine type the species requires the animal has a record with `administered_on` on or before `start_date` and `expires_on` on or after the last night (`end_date` minus one day) (`409 vaccination_missing`, with `missing`)."
)

// stay is a date range a test books, far from today so tests don't meet.
type stay struct{ start, end time.Time }

var stayBase = time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)

// nights returns a stay of n nights starting offset days after a date
// unique to this call, so stays from different tests never share nights.
func nights(offset, n int) stay {
	s := stayBase.AddDate(0, 0, int(stays.Add(40))+offset)
	if s.AddDate(1, 0, 0).After(vaccinatedUntil) {
		// A fault of the suite, not of the service: fail loudly.
		panic("psts: the tests ran out of nights before " + date(vaccinatedUntil) + "; raise vaccinatedUntil")
	}
	return stay{s, s.AddDate(0, 0, n)}
}

func (s stay) shift(start, end int) stay {
	return stay{s.start.AddDate(0, 0, start), s.end.AddDate(0, 0, end)}
}

func (s stay) body(t *suite.T, animal any, extra obj) obj {
	b := obj{refKey(t, animal): animal, "start_date": date(s.start), "end_date": date(s.end)}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func reserve(t *suite.T, animal any, s stay, extra obj) obj {
	r := t.Do("POST", "/reservations", s.body(t, animal, extra))
	t.Status(r, 201)
	return r.Obj(t)
}

func reserveIn(t *suite.T, animal any, c obj, s stay) obj {
	return reserve(t, animal, s, obj{"cage_id": c["id"]})
}

func reservationPath(id any) string { return "/reservations/" + url.PathEscape(fmt.Sprint(id)) }

// heatPeriod gives a female dog a heat period.
func heatPeriod(t *suite.T, dog any, s stay) obj {
	r := t.Do("POST", animalPath(t, dog)+"/heat-periods", obj{"start_date": date(s.start), "end_date": date(s.end)})
	t.Status(r, 201)
	return r.Obj(t)
}

var (
	intactFemale = obj{"sex": "female", "neutered": false}
	intactMale   = obj{"sex": "male", "neutered": false}
)

func init() {
	suite.Add(
		// ---- reservations ------------------------------------------------------
		suite.Test{
			ID: "v3/reservations/create", Since: "3.0.0",
			Title: "POST /reservations books a cage and returns 201 with nights and a Location header",
			Rule:  datesRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "dog", nil)
				s := nights(0, 3)
				r := t.Do("POST", "/reservations", s.body(t, a["id"], obj{"cage_id": cage(room, 1)["id"], "dropped_off_by": "Grace"}))
				t.Status(r, 201)
				res := r.Obj(t)
				t.Equal(r, "nights counts start_date up to, not including, end_date", 3, res["nights"])
				t.Equal(r, "the reservation is in the requested cage", cage(room, 1)["id"], resCage(t, res))
				t.Equal(r, "the reservation names the cage's room", room["id"], resRoom(t, res))
				t.Equal(r, "the reservation records dropped_off_by", "Grace", res["dropped_off_by"])
				id, _ := res["id"].(string)
				t.Equal(r, "Location header points at the reservation", "/reservations/"+id, r.Header.Get("Location"))
				r2 := t.Do("GET", reservationPath(id), nil)
				t.Status(r2, 200)
				t.Equal(r2, "GET returns the reservation", date(s.start), r2.Obj(t)["start_date"])
			},
		},
		badStay("end-before-start", func(s stay) stay { return stay{s.end, s.start} }),
		badStay("zero-nights", func(s stay) stay { return stay{s.start, s.start} }),
		badStay("31-nights", func(s stay) stay { return stay{s.start, s.start.AddDate(0, 0, 31)} }),
		suite.Test{
			ID: "v3/reservations/30-nights-ok", Since: "3.0.0",
			Title: "A 30-night reservation is allowed",
			Rule:  datesRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "cat", nil)
				res := reserveIn(t, a["id"], cage(room, 1), nights(0, 30))
				t.Equal(nil, "nights is 30", 30, res["nights"])
			},
		},
		suite.Test{
			ID: "v3/reservations/past-allowed", Since: "3.0.0",
			Title: "A reservation in the past is allowed",
			Rule:  "Reservations in the past are allowed (for record keeping).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "dog", nil)
				s := stay{time.Date(2021, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2021, 3, 4, 0, 0, 0, 0, time.UTC)}
				reserveIn(t, a["id"], cage(room, 1), s)
			},
		},
		suite.Test{
			ID: "v3/reservations/unknown-animal", Since: "3.0.0",
			Title: "Booking an unknown animal is 404 not_found",
			Rule:  "`404 not_found` if the animal does not exist.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, "does-not-exist", obj{"cage_id": cage(room, 1)["id"]})), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v3/reservations/one-animal", Since: "3.0.0", Until: "5.0.0",
			Title: "A reservation naming a dog and a cat, or no animal, is 400 validation_failed",
			Rule:  "Exactly one of `dog_id` and `cat_id` must be given, otherwise `400 validation_failed`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				d, c := ready(t, "dog", nil), ready(t, "cat", nil)
				both := nights(0, 2).body(t, d["id"], obj{"cage_id": cage(room, 1)["id"], "cat_id": c["id"]})
				t.Error(t.Do("POST", "/reservations", both), 400, "validation_failed")
				none := nights(0, 2).body(t, d["id"], obj{"cage_id": cage(room, 1)["id"]})
				delete(none, "dog_id")
				t.Error(t.Do("POST", "/reservations", none), 400, "validation_failed")
				res := reserveIn(t, c["id"], cage(room, 2), nights(0, 2))
				t.Equal(nil, "a cat's reservation has `cat_id` and a null `dog_id`", c["id"], ref(t, res))
				t.Equal(nil, "a cat's reservation has `cat_id`", c["id"], res["cat_id"])
			},
		},
		suite.Test{
			ID: "v3/reservations/unknown-cage", Since: "3.0.0",
			Title: "Booking an unknown cage is 400 invalid_placement",
			Rule:  "`400 invalid_placement` if `room_id` or `cage_id` does not exist or the cage is not in `room_id`.",
			Run: func(t *suite.T) {
				a := ready(t, "dog", nil)
				t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, a["id"], obj{"cage_id": "no-such-cage"})), 400, "invalid_placement")
			},
		},
		suite.Test{
			ID: "v3/reservations/overlap-same-animal", Since: "3.0.0",
			Title: "An animal booked twice for a shared night is 409 overlapping_reservation",
			Rule:  "One stay at a time: an animal has at most one reservation per night (`409 overlapping_reservation`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				a := ready(t, "dog", nil)
				s := nights(0, 3)
				reserveIn(t, a["id"], cage(room, 1), s)
				t.Error(t.Do("POST", "/reservations", s.shift(2, 2).body(t, a["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "overlapping_reservation")
			},
		},
		suite.Test{
			ID: "v3/reservations/back-to-back", Since: "3.0.0",
			Title: "A stay may start on the day the last one ends, in the same cage",
			Rule:  datesRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "dog", nil)
				s := nights(0, 3)
				reserveIn(t, a["id"], cage(room, 1), s)
				reserveIn(t, a["id"], cage(room, 1), stay{s.end, s.end.AddDate(0, 0, 2)})
			},
		},
		suite.Test{
			ID: "v3/reservations/cage-occupied", Since: "3.0.0",
			Title: "Booking a cage another animal has on a shared night is 409 cage_occupied",
			Rule:  "One animal per cage (`409 cage_occupied`), checked on every night.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 4)
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				b := ready(t, "dog", nil)
				t.Error(t.Do("POST", "/reservations", s.shift(3, 5).body(t, b["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_occupied")
				reserveIn(t, b["id"], cage(room, 1), s.shift(4, 6))
			},
		},
		suite.Test{
			ID: "v3/reservations/wrong-species", Since: "3.0.0",
			Title: "Booking a cat into a dog-only cage is 409 cage_wrong_species",
			Rule:  "A cage restricted to one species takes only that species (`409 cage_wrong_species`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large/dog")
				a := ready(t, "cat", nil)
				t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_wrong_species")
			},
		},
		suite.Test{
			ID: "v3/reservations/too-small", Since: "3.0.0",
			Title: "Booking a 12 kg dog into a small cage is 409 cage_too_small",
			Rule:  "`small` up to and including 10 kg, `medium` up to and including 25 kg, `large` anything including unknown weight (`409 cage_too_small`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "small")
				a := ready(t, "dog", obj{"weight_kg": 12})
				t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_too_small")
			},
		},

		// ---- vaccination over the whole stay ----------------------------------
		suite.Test{
			ID: "v3/vaccination/expires-mid-stay", Since: "3.0.0",
			Title: "A vaccine that expires before the last night is 409 vaccination_missing listing it",
			Rule:  vaccRule3,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 5)
				a := createAnimal(t, "cat", nil)
				addVaccination(t, a["id"], "rabies", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), s.end.AddDate(0, 0, -2))
				addVaccination(t, a["id"], "fvrcp", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), s.end.AddDate(0, 0, 10))
				r := t.Do("POST", "/reservations", s.body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]}))
				t.Error(r, 409, "vaccination_missing")
				t.Equal(r, "`missing` lists rabies", []any{"rabies"}, r.Obj(t)["missing"])
			},
		},
		suite.Test{
			ID: "v3/vaccination/expires-last-night", Since: "3.0.0",
			Title: "A vaccine that expires on the last night (end_date minus one) is enough",
			Rule:  vaccRule3,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 5)
				a := createAnimal(t, "cat", nil)
				for _, typ := range vaccines["cat"] {
					addVaccination(t, a["id"], typ, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), s.end.AddDate(0, 0, -1))
				}
				reserveIn(t, a["id"], cage(room, 1), s)
			},
		},
		suite.Test{
			ID: "v3/vaccination/administered-after-start", Since: "3.0.0",
			Title: "A vaccine given after start_date doesn't count",
			Rule:  vaccRule3,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 5)
				a := createAnimal(t, "cat", nil)
				addVaccination(t, a["id"], "rabies", time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), vaccinatedUntil)
				addVaccination(t, a["id"], "fvrcp", s.start.AddDate(0, 0, 1), vaccinatedUntil)
				r := t.Do("POST", "/reservations", s.body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]}))
				t.Error(r, 409, "vaccination_missing")
				t.Equal(r, "`missing` lists fvrcp", []any{"fvrcp"}, r.Obj(t)["missing"])
			},
		},

		// ---- heat periods ----------------------------------------------------
		suite.Test{
			ID: "v3/heat/periods-crud", Since: "3.0.0",
			Title: "Heat periods are recorded, listed by start_date and deleted",
			Rule:  "A dog's heat periods: `GET`/`POST .../heat-periods`, ordered by `start_date` ascending; `DELETE .../{heat_period_id}`.",
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", intactFemale)
				s := nights(0, 5)
				late := heatPeriod(t, d["id"], s.shift(20, 20))
				early := heatPeriod(t, d["id"], s)
				r := t.Do("GET", animalPath(t, d["id"])+"/heat-periods", nil)
				t.Status(r, 200)
				var got []obj
				for _, it := range r.Arr(t) {
					if m, ok := it.(obj); ok {
						got = append(got, m)
					}
				}
				t.Equal(r, "periods are listed by start_date", []string{early["id"].(string), late["id"].(string)}, ids(got))
				t.Status(t.Do("DELETE", animalPath(t, d["id"])+"/heat-periods/"+url.PathEscape(early["id"].(string)), nil), 204)
				r2 := t.Do("GET", animalPath(t, d["id"])+"/heat-periods", nil)
				t.Status(r2, 200)
				t.Equal(r2, "a deleted period is gone", 1, len(r2.Arr(t)))
			},
		},
		heatNotApplicable("male", "dog", intactMale),
		heatNotApplicable("spayed", "dog", obj{"sex": "female", "neutered": true}),
		since(heatNotApplicable("cat", "cat", intactFemale), "5.0.0"),
		suite.Test{
			ID: "v3/heat/periods-overlap", Since: "3.0.0",
			Title: "Overlapping heat periods for one dog are 409 overlapping_heat_period",
			Rule:  "Periods for the same dog may not overlap (`409 overlapping_heat_period`).",
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", intactFemale)
				s := nights(0, 5)
				heatPeriod(t, d["id"], s)
				r := t.Do("POST", animalPath(t, d["id"])+"/heat-periods", obj{"start_date": date(s.end.AddDate(0, 0, -1)), "end_date": date(s.end.AddDate(0, 0, 3))})
				t.Error(r, 409, "overlapping_heat_period")
				heatPeriod(t, d["id"], stay{s.end, s.end.AddDate(0, 0, 3)})
			},
		},
		suite.Test{
			ID: "v3/heat/in-heat-today", Since: "3.0.0",
			Title: "in_heat says whether today falls inside a heat period",
			Rule:  "`in_heat` on a dog is read-only and says whether today (UTC) falls inside one of its periods.",
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", intactFemale)
				t.Equal(nil, "a female with no periods is not in heat", false, d["in_heat"])
				heatPeriod(t, d["id"], stay{today().AddDate(0, 0, -1), today().AddDate(0, 0, 2)})
				r, got := getAnimal(t, d["id"])
				t.Equal(r, "a period covering today puts her in heat", true, got["in_heat"])
				later := createAnimal(t, "dog", intactFemale)
				heatPeriod(t, later["id"], stay{today().AddDate(0, 0, 1), today().AddDate(0, 0, 4)})
				r, got = getAnimal(t, later["id"])
				t.Equal(r, "a period starting tomorrow doesn't", false, got["in_heat"])
			},
		},
		suite.Test{
			ID: "v3/heat/conflict-on-shared-night", Since: "3.0.0",
			Title: "A female in heat on a shared night can't be booked next to an intact male: 409 heat_conflict",
			Rule:  "On a night inside one of a female dog's heat periods, she may not share a room with an intact male dog (`409 heat_conflict`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 6)
				reserveIn(t, ready(t, "dog", intactMale)["id"], cage(room, 1), s.shift(0, -3))
				f := ready(t, "dog", intactFemale)
				heatPeriod(t, f["id"], s.shift(2, 0))
				t.Error(t.Do("POST", "/reservations", s.body(t, f["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "heat_conflict")
			},
		},
		suite.Test{
			ID: "v3/heat/no-conflict-outside-period", Since: "3.0.0",
			Title: "Heat only matters on nights inside the period",
			Rule:  "On a night inside one of a female dog's heat periods, she may not share a room with an intact male dog.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 6)
				// The male stays nights 0-2, her heat starts on night 3.
				reserveIn(t, ready(t, "dog", intactMale)["id"], cage(room, 1), s.shift(0, -3))
				f := ready(t, "dog", intactFemale)
				heatPeriod(t, f["id"], s.shift(3, 5))
				reserveIn(t, f["id"], cage(room, 2), s)
			},
		},
		suite.Test{
			ID: "v3/heat/male-joins", Since: "3.0.0",
			Title: "An intact male booked next to a female on a night she is in heat is 409 heat_conflict",
			Rule:  "The heat rule applies in either direction.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 4)
				f := ready(t, "dog", intactFemale)
				heatPeriod(t, f["id"], s)
				reserveIn(t, f["id"], cage(room, 1), s)
				m := ready(t, "dog", intactMale)
				t.Error(t.Do("POST", "/reservations", s.shift(3, 3).body(t, m["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "heat_conflict")
			},
		},

		// ---- cats and dogs -------------------------------------------------------
		suite.Test{
			ID: "v3/friendly/conflict", Since: "3.0.0",
			Title: "A dog of unknown cat-friendliness booked next to a cat on a shared night is 409 compatibility_conflict",
			Rule:  "A dog and a cat may share a room only if the dog's `cat_friendly` is `true` and the cat's `dog_friendly` is `true` (`409 compatibility_conflict`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 3)
				reserveIn(t, ready(t, "cat", obj{"dog_friendly": true})["id"], cage(room, 1), s)
				d := ready(t, "dog", nil)
				t.Error(t.Do("POST", "/reservations", s.body(t, d["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "compatibility_conflict")
				reserveIn(t, d["id"], cage(room, 2), stay{s.end, s.end.AddDate(0, 0, 2)})
			},
		},
		suite.Test{
			ID: "v3/friendly/heat-wins", Since: "3.0.0",
			Title: "When both heat and cat/dog rules fail, the error is heat_conflict",
			Rule:  "Rules 1 to 5 are checked first, in that order; if several of 6 and 7 fail, `heat_conflict` wins.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large", "large")
				s := nights(0, 3)
				reserveIn(t, ready(t, "dog", obj{"sex": "male", "neutered": false, "cat_friendly": false})["id"], cage(room, 1), s)
				reserveIn(t, ready(t, "cat", nil)["id"], cage(room, 2), stay{s.end, s.end.AddDate(0, 0, 3)})
				f := ready(t, "dog", obj{"sex": "female", "neutered": false, "cat_friendly": false})
				heatPeriod(t, f["id"], s)
				// Her stay overlaps the male (heat) and the cat (compatibility).
				body := stay{s.start, s.end.AddDate(0, 0, 2)}.body(t, f["id"], obj{"cage_id": cage(room, 3)["id"]})
				t.Error(t.Do("POST", "/reservations", body), 409, "heat_conflict")
			},
		},

		// ---- automatic placement ---------------------------------------------
		suite.Test{
			ID: "v3/auto/smallest-cage", Since: "3.0.0",
			Title: "With only room_id, a 5 kg dog gets the small cage of [large, small]",
			Rule:  "When no `cage_id` is given, the cage is chosen among cages (in `room_id`, if given) that satisfy every rule for the whole stay: smallest size, then the room created earliest, then the lowest cage number.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "small")
				a := ready(t, "dog", obj{"weight_kg": 5})
				res := reserve(t, a["id"], nights(0, 2), obj{"room_id": room["id"]})
				t.Equal(nil, "the dog gets cage 2, the small one", cage(room, 2)["id"], resCage(t, res))
			},
		},
		suite.Test{
			ID: "v3/auto/whole-stay", Since: "3.0.0",
			Title: "Automatic placement picks a cage free for the whole stay",
			Rule:  "A whole stay is always in one cage.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 5)
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s.shift(3, 0))
				a := ready(t, "dog", nil)
				res := reserve(t, a["id"], s, obj{"room_id": room["id"]})
				t.Equal(nil, "cage 1 is taken for part of the stay, so cage 2 is used", cage(room, 2)["id"], resCage(t, res))
			},
		},
		suite.Test{
			ID: "v3/auto/room-full", Since: "3.0.0",
			Title: "With room_id and no cage free for the whole stay, the result is 409 room_full",
			Rule:  "If none qualifies the result is `409 room_full` (with `room_id`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 4)
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s.shift(2, 2))
				a := ready(t, "dog", nil)
				t.Error(t.Do("POST", "/reservations", s.body(t, a["id"], obj{"room_id": room["id"]})), 409, "room_full")
			},
		},

		// ---- location and rooms by date ---------------------------------------
		suite.Test{
			ID: "v3/location/by-date", Since: "3.0.0",
			Title: "An animal's location with ?date= shows the booked cage, and 409 not_booked on other nights",
			Rule:  "Returns the room and cage from the animal's reservation covering `date`. With no such reservation this is `409 not_booked`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "cat", nil)
				s := nights(0, 3)
				res := reserveIn(t, a["id"], cage(room, 1), s)
				r := t.Do("GET", animalPath(t, a["id"])+"/location?date="+date(s.start.AddDate(0, 0, 2)), nil)
				t.Status(r, 200)
				loc := r.Obj(t)
				t.Equal(r, "location on the last night shows the cage", cage(room, 1)["id"], loc["cage_id"])
				t.Equal(r, "location names the reservation", res["id"], loc["reservation_id"])
				t.Error(t.Do("GET", animalPath(t, a["id"])+"/location?date="+date(s.end), nil), 409, "not_booked")
			},
		},
		suite.Test{
			ID: "v3/location/today", Since: "3.0.0",
			Title: "Location without date looks at today",
			Rule:  "`date` defaults to today (UTC).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "dog", nil)
				t.Error(t.Do("GET", animalPath(t, a["id"])+"/location", nil), 409, "not_booked")
				reserveIn(t, a["id"], cage(room, 1), stay{today(), today().AddDate(0, 0, 2)})
				r := t.Do("GET", animalPath(t, a["id"])+"/location", nil)
				t.Status(r, 200)
				t.Equal(r, "today's location is the booked cage", cage(room, 1)["id"], r.Obj(t)["cage_id"])
			},
		},
		suite.Test{
			ID: "v3/rooms/by-date", Since: "3.0.0",
			Title: "GET /rooms/{room_id}?date= shows who is booked into each cage that night",
			Rule:  "The animal on a cage is the one booked into it on the requested night, or `null`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				a := ready(t, "dog", nil)
				s := nights(0, 2)
				res := reserveIn(t, a["id"], cage(room, 2), s)
				r := t.Do("GET", roomPath(room["id"])+"?date="+date(s.start), nil)
				t.Status(r, 200)
				on := r.Obj(t)
				t.Equal(r, "cage 2 holds the dog that night", a["id"], ref(t, cage(on, 2)))
				t.Equal(r, "cage 2 names the reservation", res["id"], cage(on, 2)["reservation_id"])
				t.Equal(r, "cage 1 is free", nil, ref(t, cage(on, 1)))
				r2 := t.Do("GET", roomPath(room["id"])+"?date="+date(s.end), nil)
				t.Status(r2, 200)
				t.Equal(r2, "on end_date the cage is free again", nil, ref(t, cage(r2.Obj(t), 2)))
			},
		},
		suite.Test{
			ID: "v3/rooms/free-count-by-date", Since: "3.0.0",
			Title: "GET /rooms?date= counts free cages for that night",
			Rule:  "`free_cage_count` is for the night given by `date`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				s := nights(0, 2)
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				for _, tc := range []struct {
					day  time.Time
					free int
				}{{s.start, 1}, {s.end, 2}} {
					r := t.Do("GET", "/rooms?date="+date(tc.day), nil)
					t.Status(r, 200)
					for _, it := range r.Arr(t) {
						if m, ok := it.(obj); ok && m["id"] == room["id"] {
							t.Equal(r, "free_cage_count on "+date(tc.day), tc.free, m["free_cage_count"])
						}
					}
				}
			},
		},

		// ---- listing, cancelling and deleting -----------------------------------
		suite.Test{
			ID: "v3/reservations/list-filters", Since: "3.0.0",
			Title: "GET /reservations filters by animal and date, ordered by start_date",
			Rule:  "Ordered by `start_date` ascending, then `created_at` ascending. Filters combine with AND; `date` keeps reservations covering that night.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "dog", nil)
				s := nights(0, 2)
				later := reserveIn(t, a["id"], cage(room, 1), s.shift(5, 5))
				first := reserveIn(t, a["id"], cage(room, 1), s)
				got, r := listAll(t, "/reservations", url.Values{refKey(t, a["id"]): {a["id"].(string)}})
				t.Equal(r, "the animal's reservations, by start_date", []string{first["id"].(string), later["id"].(string)}, ids(got))
				got, r = listAll(t, "/reservations", url.Values{refKey(t, a["id"]): {a["id"].(string)}, "date": {date(s.start.AddDate(0, 0, 1))}})
				t.Equal(r, "date keeps only the reservation covering that night", []string{first["id"].(string)}, ids(got))
				got, r = listAll(t, "/reservations", url.Values{"room_id": {room["id"].(string)}})
				t.Equal(r, "room_id keeps the room's reservations", 2, len(got))
			},
		},
		suite.Test{
			ID: "v3/reservations/cancel", Since: "3.0.0",
			Title: "Cancelling a reservation is 204, frees the cage and the reservation is gone",
			Rule:  "`DELETE /reservations/{reservation_id}` removes the reservation entirely, whatever its dates.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				s := nights(0, 3)
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
				t.Status(t.Do("DELETE", reservationPath(res["id"]), nil), 204)
				t.Error(t.Do("GET", reservationPath(res["id"]), nil), 404, "not_found")
				reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), s)
			},
		},
		suite.Test{
			ID: "v3/reservations/delete-animal", Since: "3.0.0",
			Title: "An animal with a reservation can't be deleted (409 has_reservations) until it is cancelled",
			Rule:  "An animal with any reservation (past or future) cannot be deleted (`409 has_reservations`).",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				a := ready(t, "cat", nil)
				res := reserveIn(t, a["id"], cage(room, 1), nights(0, 2))
				t.Error(t.Do("DELETE", animalPath(t, a["id"]), nil), 409, "has_reservations")
				t.Status(t.Do("DELETE", reservationPath(res["id"]), nil), 204)
				t.Status(t.Do("DELETE", animalPath(t, a["id"]), nil), 204)
			},
		},
		suite.Test{
			ID: "v3/reservations/delete-room", Since: "3.0.0",
			Title: "A room with a reservation can't be deleted: 409 room_has_reservations",
			Rule:  "Fails with `409 room_has_reservations` while any reservation (past or future) uses a cage in the room.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				res := reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 1), nights(0, 2))
				t.Error(t.Do("DELETE", roomPath(room["id"]), nil), 409, "room_has_reservations")
				t.Status(t.Do("DELETE", reservationPath(res["id"]), nil), 204)
				t.Status(t.Do("DELETE", roomPath(room["id"]), nil), 204)
			},
		},
		suite.Test{
			ID: "v3/reservations/later-changes-keep", Since: "3.0.0",
			Title: "Later changes to an animal don't cancel its reservation",
			Rule:  "Later changes to an animal (weight, heat periods, vaccinations, friendliness) do not invalidate existing reservations.",
			Run: func(t *suite.T) {
				room := createRoom(t, "small")
				a := ready(t, "dog", obj{"weight_kg": 6})
				res := reserveIn(t, a["id"], cage(room, 1), nights(0, 2))
				t.Status(putAnimal(t, a["id"], animalInput("dog", obj{"name": a["name"], "weight_kg": 40})), 200)
				r := t.Do("GET", reservationPath(res["id"]), nil)
				t.Status(r, 200)
				t.Equal(r, "the reservation keeps its cage", cage(room, 1)["id"], resCage(t, r.Obj(t)))
			},
		},
		suite.Test{
			ID: "v3/visits-removed", Since: "3.0.0",
			Title: "Check-in is gone in 3.0.0",
			Rule:  "Check-in, check-out, move and visit history are removed.",
			Run: func(t *suite.T) {
				a := ready(t, "dog", nil)
				r := t.Do("POST", animalPath(t, a["id"])+"/check-in", nil)
				t.True(r, "check-in no longer exists", r.Status == 404 || r.Status == 405,
					"404 or 405", fmt.Sprint(r.Status))
			},
		},
	)
}

func badStay(slug string, change func(stay) stay) suite.Test {
	return suite.Test{
		ID: "v3/reservations/rejects-" + slug, Since: "3.0.0",
		Title: "A reservation with " + slug + " is 400 validation_failed",
		Rule:  datesRule,
		Run: func(t *suite.T) {
			room := createRoom(t, "large")
			a := ready(t, "dog", nil)
			s := change(nights(0, 3))
			t.Error(t.Do("POST", "/reservations", s.body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]})), 400, "validation_failed")
		},
	}
}

func since(t suite.Test, v string) suite.Test {
	t.Since = v
	return t
}

func heatNotApplicable(slug, species string, over obj) suite.Test {
	return suite.Test{
		ID: "v3/heat/not-applicable-" + slug, Since: "3.0.0",
		Title: "A heat period for a " + slug + " is 409 not_applicable",
		Rule:  "Only for female dogs that are not neutered, otherwise `409 not_applicable`.",
		Run: func(t *suite.T) {
			a := createAnimal(t, species, over)
			s := nights(0, 3)
			t.Error(t.Do("POST", animalPath(t, a["id"])+"/heat-periods", obj{"start_date": date(s.start), "end_date": date(s.end)}), 409, "not_applicable")
		},
	}
}
