package animals

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// 3.2.0: a second location.

const (
	locationRule = "Every room is at one location, and a reservation is at its room's location. There is always a location with code `MAIN`. Each location has its own rates; a new location starts with the rates `MAIN` has at that moment, and `GET`/`PUT /prices` are `MAIN`'s rates. A reservation is priced at its location's rates."
	siteInvRule  = "An invoice is for one location: its reservations must all be at the same location (`409 mixed_locations`). Its number starts with the location's code at the time it was issued, then the year and a six-digit sequence per location and year: `TOWN-2027-000001`."
	movedRule    = "Everything that exists moves to location `MAIN`, named Main, which the upgrade creates. Existing invoices keep their numbers (`2027-000042`), and `MAIN`'s sequence carries on from the last of them: the next invoice at `MAIN` that year is `MAIN-2027-000043`."
)

func locationCode() string {
	return fmt.Sprintf("L%06d", (seq.Add(1)*7919)%1_000_000)
}

func createLocation(t *suite.T) obj {
	r := t.Do("POST", "/locations", obj{"name": uniq("Site"), "code": locationCode()})
	t.Status(r, 201)
	return r.Obj(t)
}

func locationPath(id any) string { return "/locations/" + url.PathEscape(fmt.Sprint(id)) }

// roomAt makes a room with these cages at a location.
func roomAt(t *suite.T, loc any, sizes ...string) obj {
	cages := []any{}
	for _, s := range sizes {
		cages = append(cages, obj{"size": s})
	}
	r := t.Do("POST", "/rooms", obj{"name": uniq("Room"), "location_id": loc, "cages": cages})
	t.Status(r, 201)
	return r.Obj(t)
}

// splitNumber splits an invoice number into code (maybe ""), year and sequence.
func splitNumber(n string) (string, string, int) {
	parts := strings.Split(n, "-")
	code := ""
	if len(parts) == 3 {
		code, parts = parts[0], parts[1:]
	}
	if len(parts) != 2 {
		return "", "", -1
	}
	i, err := strconv.Atoi(parts[1])
	if err != nil {
		return "", "", -1
	}
	return code, parts[0], i
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "3.2.0", ID: "upgrade/3.2.0/everything-at-main",
		Title: "Rooms, reservations and invoices from 3.1.0 are at location MAIN; old invoice numbers stay, and MAIN's numbering carries on from them",
		Rule:  movedRule,
		Before: func(t *suite.T) map[string]string {
			o, d, _, dogs, _ := pricedPair(t)
			a := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
			b := reserveIn(t, d["id"], cage(dogs, 1), nights(0, 1))
			_, inv := invoice(t, o["id"], a["id"])
			r := t.Do("GET", "/prices", nil)
			t.Status(r, 200)
			return map[string]string{"owner": fmt.Sprint(o["id"]), "room": fmt.Sprint(dogs["id"]), "res": fmt.Sprint(a["id"]),
				"open": fmt.Sprint(b["id"]), "invoice": fmt.Sprint(inv["id"]), "number": fmt.Sprint(inv["number"]), "prices": mustJSON(r.Obj(t))}
		},
		After: func(t *suite.T, s map[string]string) {
			main := mainLocation(t)
			r := t.Do("GET", locationPath(main), nil)
			t.Status(r, 200)
			t.Equal(r, "the upgrade names MAIN Main", "Main", r.Obj(t)["name"])
			_, room := getRoom(t, s["room"])
			t.Equal(nil, "an existing room is at MAIN", main, room["location_id"])
			r2 := t.Do("GET", reservationPath(s["res"]), nil)
			t.Status(r2, 200)
			t.Equal(r2, "an existing reservation is at MAIN", main, r2.Obj(t)["location_id"])
			r3 := t.Do("GET", "/invoices/"+url.PathEscape(s["invoice"]), nil)
			t.Status(r3, 200)
			old := r3.Obj(t)
			t.Equal(r3, "an existing invoice keeps its number", s["number"], old["number"])
			t.Equal(r3, "an existing invoice is at MAIN", main, old["location_id"])
			r4 := t.Do("GET", locationPath(main)+"/prices", nil)
			t.Status(r4, 200)
			t.Equal(r4, "MAIN has the rates from before", s["prices"], mustJSON(r4.Obj(t)))
			_, inv := invoice(t, s["owner"], s["open"])
			_, year, n := splitNumber(s["number"])
			code, nyear, nn := splitNumber(fmt.Sprint(inv["number"]))
			t.Equal(nil, "the next invoice at MAIN starts with MAIN", "MAIN", code)
			if nyear == year {
				t.Equal(nil, "MAIN's numbering carries on from the last invoice", n+1, nn)
			}
		},
	})

	suite.Add(
		suite.Test{
			ID: "v3/locations/create", Since: "3.2.0",
			Title: "Admins create locations with unique codes; staff can't",
			Rule:  "`POST /locations`: admins only. A code another location has is `409 location_code_taken`. Codes are 2 to 8 capital letters or digits.",
			Run: func(t *suite.T) {
				code := locationCode()
				r := t.Do("POST", "/locations", obj{"name": "Across Town", "code": code})
				t.Status(r, 201)
				loc := r.Obj(t)
				t.Equal(r, "Location header", locationPath(loc["id"]), r.Header.Get("Location"))
				t.Error(t.Do("POST", "/locations", obj{"name": "Again", "code": code}), 409, "location_code_taken")
				t.Error(t.Do("POST", "/locations", obj{"name": "Bad", "code": "town"}), 400, "validation_failed")
				tok, _ := logIn(t, credentials(t)["staff"])
				t.Error(t.DoWith("POST", "/locations", obj{"name": "Staff", "code": locationCode()}, bearer(tok)), 403, "forbidden")
				t.Status(t.DoWith("GET", "/locations", nil, bearer(tok)), 200)
				r2 := t.Do("GET", "/locations?code="+code, nil)
				t.Status(r2, 200)
				t.Equal(r2, "GET /locations?code= finds it", 1, len(r2.Arr(t)))
			},
		},
		suite.Test{
			ID: "v3/locations/main-code-fixed", Since: "3.2.0",
			Title: "MAIN's code can't change (409 main_location); other locations' can",
			Rule:  "`PUT /locations/{location_id}`: `MAIN`'s code can't change (`409 main_location`).",
			Run: func(t *suite.T) {
				main := mainLocation(t)
				t.Error(t.Do("PUT", locationPath(main), obj{"name": "Main", "code": "HQ" + locationCode()[1:4]}), 409, "main_location")
				loc := createLocation(t)
				code := locationCode()
				r := t.Do("PUT", locationPath(loc["id"]), obj{"name": "Renamed", "code": code})
				t.Status(r, 200)
				t.Equal(r, "the new code", code, r.Obj(t)["code"])
			},
		},
		suite.Test{
			ID: "v3/locations/room-needs-location", Since: "3.2.0",
			Title: "A room needs a location_id (400), which must exist (422 unknown_location)",
			Rule:  "`POST /rooms`: `location_id` is required; an unknown one is `422 unknown_location`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/rooms", obj{"name": uniq("Room"), "cages": []any{obj{"size": "large"}}}), 400, "validation_failed")
				t.Error(t.Do("POST", "/rooms", obj{"name": uniq("Room"), "location_id": "no-such-location", "cages": []any{obj{"size": "large"}}}), 422, "unknown_location")
				loc := createLocation(t)
				room := roomAt(t, loc["id"], "large")
				t.Equal(nil, "the room is at its location", loc["id"], room["location_id"])
				r := t.Do("GET", "/rooms?location_id="+url.QueryEscape(fmt.Sprint(loc["id"])), nil)
				t.Status(r, 200)
				t.Equal(r, "GET /rooms?location_id= lists the location's rooms", 1, len(r.Arr(t)))
			},
		},
		suite.Test{
			ID: "v3/locations/prices", Since: "3.2.0",
			Title: "A new location starts with MAIN's rates, and its reservations are priced at its own rates",
			Rule:  locationRule,
			Run: func(t *suite.T) {
				setPrices(t, "EUR", 1000, 2000, 3000)
				loc := createLocation(t)
				r := t.Do("GET", locationPath(loc["id"])+"/prices", nil)
				t.Status(r, 200)
				t.Equal(r, "a new location has MAIN's rates", obj{"currency": "EUR", "small": 1000, "medium": 2000, "large": 3000}, r.Obj(t))
				r2 := t.Do("PUT", locationPath(loc["id"])+"/prices", obj{"currency": "EUR", "small": 1100, "medium": 2200, "large": 3300})
				t.Status(r2, 200)
				r3 := t.Do("GET", "/prices", nil)
				t.Status(r3, 200)
				t.Equal(r3, "/prices is still MAIN's", 3000, r3.Obj(t)["large"])
				room := roomAt(t, loc["id"], "large")
				a := ready(t, "cat", obj{"owner": obj{"name": "Town", "phone": phone()}})
				res := reserveIn(t, a["id"], cage(room, 1), nights(0, 2))
				t.Equal(nil, "the reservation is at the room's location", loc["id"], res["location_id"])
				checkPrice(t, "a stay across town", res["id"], 3300, 6600, 0, 6600)
				tok, _ := logIn(t, credentials(t)["staff"])
				t.Error(t.DoWith("PUT", locationPath(loc["id"])+"/prices", obj{"currency": "EUR", "small": 1, "medium": 1, "large": 1}, bearer(tok)), 403, "forbidden")
			},
		},
		suite.Test{
			ID: "v3/locations/auto-placement", Since: "3.2.0",
			Title: "POST /reservations with location_id places the animal at that location only",
			Rule:  "`location_id` in a reservation limits automatic placement to this location. `400 invalid_placement` when `location_id` does not exist or the room is not at it.",
			Run: func(t *suite.T) {
				loc := createLocation(t)
				room := roomAt(t, loc["id"], "large")
				a := ready(t, "cat", nil)
				res := reserve(t, a["id"], nights(0, 1), obj{"location_id": loc["id"]})
				t.Equal(nil, "placed at the location", loc["id"], res["location_id"])
				t.Equal(nil, "in its only room", room["id"], resRoom(t, res))
				other := createLocation(t)
				r := t.Do("POST", "/reservations", nights(0, 1).body(t, a["id"], obj{"location_id": other["id"], "room_id": room["id"]}))
				t.Error(r, 400, "invalid_placement")
				t.Error(t.Do("POST", "/reservations", nights(0, 1).body(t, a["id"], obj{"location_id": "no-such-location"})), 400, "invalid_placement")
			},
		},
		suite.Test{
			ID: "v3/locations/invoices", Since: "3.2.0",
			Title: "Invoices are per location, numbered with its code; mixing locations is 409 mixed_locations",
			Rule:  siteInvRule,
			Run: func(t *suite.T) {
				loc := createLocation(t)
				o := createOwner(t, "Two Sites", phone())
				c := of(t, "cat", o["id"], nil)
				vaccinate(t, c)
				here := reserveIn(t, c["id"], cage(roomAt(t, loc["id"], "large"), 1), nights(0, 1))
				there := reserveIn(t, c["id"], cage(createRoom(t, "large"), 1), nights(0, 1))
				t.Error(t.Do("POST", "/invoices", obj{"owner_id": o["id"], "reservation_ids": []any{here["id"], there["id"]}}), 409, "mixed_locations")
				r, inv := invoice(t, o["id"], here["id"])
				code, year, n := splitNumber(fmt.Sprint(inv["number"]))
				t.Equal(r, "the number starts with the location's code", loc["code"], code)
				t.Equal(r, "then this year", strconv.Itoa(today().Year()), year)
				t.Equal(r, "a new location's first invoice is 000001", 1, n)
				t.Equal(r, "the invoice is at the location", loc["id"], inv["location_id"])
				r2 := t.Do("GET", "/invoices?location_id="+url.QueryEscape(fmt.Sprint(loc["id"])), nil)
				t.Status(r2, 200)
				items, _ := r2.Obj(t)["items"].([]any)
				t.Equal(r2, "GET /invoices?location_id= lists the location's invoice", 1, len(items))
			},
		},
		suite.Test{
			ID: "v3/locations/code-change-keeps-numbers", Since: "3.2.0",
			Title: "Changing a location's code keeps issued numbers; the next invoice has the new code and the next number",
			Rule:  siteInvRule + " Invoices already issued keep their numbers.",
			Run: func(t *suite.T) {
				loc := createLocation(t)
				room := roomAt(t, loc["id"], "large")
				o := createOwner(t, "Renamer", phone())
				c := of(t, "cat", o["id"], nil)
				vaccinate(t, c)
				_, first := invoice(t, o["id"], reserveIn(t, c["id"], cage(room, 1), nights(0, 1))["id"])
				code := locationCode()
				t.Status(t.Do("PUT", locationPath(loc["id"]), obj{"name": "Renamed", "code": code}), 200)
				r := t.Do("GET", "/invoices/"+url.PathEscape(fmt.Sprint(first["id"])), nil)
				t.Status(r, 200)
				t.Equal(r, "the issued invoice keeps its number", first["number"], r.Obj(t)["number"])
				r2, second := invoice(t, o["id"], reserveIn(t, c["id"], cage(room, 1), nights(0, 1))["id"])
				c2, _, n2 := splitNumber(fmt.Sprint(second["number"]))
				t.Equal(r2, "the next invoice has the new code", code, c2)
				t.Equal(r2, "and the next number of the location", 2, n2)
			},
		},
		suite.Test{
			ID: "v3/audit/location", Since: "3.2.0",
			Title: "Creating a location and changing its rates are audited",
			Rule:  auditRule + " Creating or replacing a location is entity `location`; changing a location's rates is entity `prices` with `entity_id` the location's id.",
			Run: func(t *suite.T) {
				loc := createLocation(t)
				t.Status(t.Do("PUT", locationPath(loc["id"])+"/prices", obj{"currency": "EUR", "small": 1, "medium": 2, "large": 3}), 200)
				es, last := audit(t, "location", loc["id"])
				t.Equal(last, "one create", []any{"create"}, actions(es))
				ps, plast := audit(t, "prices", loc["id"])
				t.Equal(plast, "one rates update", []any{"update"}, actions(ps))
			},
		},
	)
}
