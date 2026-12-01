package v1

import (
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	inHeatRule = "`in_heat` rules: for males it must be omitted or `null`. For females it defaults to `false`, and may be `true` only if `neutered` is `false`. Violations are `400 validation_failed`."
	heatRule   = "A dog in heat may not share a room with an intact (not neutered) male, in either direction. Check-in and move fail with `409 heat_conflict`, and automatic placement skips rooms that would break this rule."
)

var (
	heatFemale  = obj{"sex": "female", "neutered": false, "in_heat": true}
	coolFemale  = obj{"sex": "female", "neutered": false, "in_heat": false}
	intactMale  = obj{"sex": "male", "neutered": false}
	neuterdMale = obj{"sex": "male", "neutered": true}
)

func init() {
	add(
		suite.Test{
			ID: "v1/heat/female-defaults-false", Since: "1.4.0",
			Title: "A female registered without in_heat has in_heat: false",
			Rule:  inHeatRule,
			Run: func(t *suite.T) {
				d := createDog(t, obj{"sex": "female", "neutered": false})
				t.Equal(nil, "a female's in_heat defaults to false", false, d["in_heat"])
			},
		},
		suite.Test{
			ID: "v1/heat/male-null", Since: "1.4.0",
			Title: "A male has in_heat: null",
			Rule:  "`in_heat` is always `null` for males; `true` or `false` for females.",
			Run: func(t *suite.T) {
				d := createDog(t, intactMale)
				v, present := d["in_heat"]
				t.True(nil, "a male's in_heat is present and null", present && v == nil, "null", show(v))
			},
		},
		suite.Test{
			ID: "v1/heat/female-in-heat", Since: "1.4.0",
			Title: "An intact female can be registered in heat",
			Rule:  inHeatRule,
			Run: func(t *suite.T) {
				d := createDog(t, heatFemale)
				t.Equal(nil, "in_heat is stored", true, d["in_heat"])
			},
		},
		badHeat("neutered-female", "a spayed female in heat", obj{"sex": "female", "neutered": true, "in_heat": true}),
		badHeat("male-true", "a male with in_heat true", obj{"sex": "male", "neutered": false, "in_heat": true}),
		badHeat("male-false", "a male with in_heat false", obj{"sex": "male", "neutered": false, "in_heat": false}),

		// ---- PUT /dogs/{dog_id}/heat ---------------------------------------
		suite.Test{
			ID: "v1/heat/shortcut-sets", Since: "1.4.0",
			Title: "PUT /dogs/{dog_id}/heat sets a female's in_heat and returns the dog",
			Rule:  "Shortcut for the front desk so staff need not send the whole dog.",
			Run: func(t *suite.T) {
				d := createDog(t, coolFemale)
				r := t.Do("PUT", dogPath(d["id"])+"/heat", obj{"in_heat": true})
				t.Status(r, 200)
				t.Equal(r, "the returned dog is in heat", true, r.Obj(t)["in_heat"])
				r2, got := getDog(t, d["id"])
				t.Equal(r2, "the change is stored", true, got["in_heat"])
				t.Equal(r2, "other fields are untouched", d["name"], got["name"])
			},
		},
		suite.Test{
			ID: "v1/heat/shortcut-male-409", Since: "1.4.0",
			Title: "PUT /dogs/{dog_id}/heat for a male is 409 not_applicable",
			Rule:  "Calling it for a male dog fails with `409` and code `not_applicable` instead of `400`.",
			Run: func(t *suite.T) {
				d := createDog(t, intactMale)
				t.Error(t.Do("PUT", dogPath(d["id"])+"/heat", obj{"in_heat": true}), 409, "not_applicable")
			},
		},
		suite.Test{
			ID: "v1/heat/shortcut-neutered-400", Since: "1.4.0",
			Title: "PUT /dogs/{dog_id}/heat true for a spayed female is 400 validation_failed",
			Rule:  "Same rules as `in_heat` on `PUT /dogs/{dog_id}`: `true` only if `neutered` is `false`.",
			Run: func(t *suite.T) {
				d := createDog(t, obj{"sex": "female", "neutered": true})
				t.Error(t.Do("PUT", dogPath(d["id"])+"/heat", obj{"in_heat": true}), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v1/heat/shortcut-unknown-404", Since: "1.4.0",
			Title: "PUT /dogs/{dog_id}/heat for an unknown dog is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("PUT", dogPath("does-not-exist")+"/heat", obj{"in_heat": true}), 404, "not_found")
			},
		},

		// ---- filter --------------------------------------------------------
		suite.Test{
			ID: "v1/heat/filter", Since: "1.4.0",
			Title: "GET /dogs?in_heat=true|false filters on in_heat; males never match",
			Rule:  "Only dogs whose `in_heat` matches. Males never match.",
			Run: func(t *suite.T) {
				hot := createDog(t, heatFemale)["id"].(string)
				cool := createDog(t, coolFemale)["id"].(string)
				male := createDog(t, intactMale)["id"].(string)
				got, r := listAll(t, "/dogs", url.Values{"in_heat": {"true"}})
				t.True(r, "in_heat=true includes a female in heat", indexOf(ids(got), hot) >= 0, "included", "missing")
				t.True(r, "in_heat=true excludes a female not in heat", indexOf(ids(got), cool) < 0, "excluded", "included")
				t.True(r, "in_heat=true excludes males", indexOf(ids(got), male) < 0, "excluded", "included")
				got, r = listAll(t, "/dogs", url.Values{"in_heat": {"false"}})
				t.True(r, "in_heat=false includes a female not in heat", indexOf(ids(got), cool) >= 0, "included", "missing")
				t.True(r, "in_heat=false excludes a female in heat", indexOf(ids(got), hot) < 0, "excluded", "included")
				t.True(r, "in_heat=false excludes males", indexOf(ids(got), male) < 0, "excluded", "included")
			},
		},

		// ---- placement -----------------------------------------------------
		heatPlacement("female-into-male-room", intactMale, heatFemale, "heat_conflict"),
		heatPlacement("male-into-heat-room", heatFemale, intactMale, "heat_conflict"),
		heatPlacement("neutered-male-ok", heatFemale, neuterdMale, ""),
		heatPlacement("female-not-in-heat-ok", intactMale, coolFemale, ""),
		suite.Test{
			ID: "v1/heat/move-conflict", Since: "1.4.0",
			Title: "Moving a female in heat into a room with an intact male is 409 heat_conflict",
			Rule:  heatRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, readyDog(t, intactMale)["id"], cage(room, 1))
				d := readyDog(t, heatFemale)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 2)["id"]}), 409, "heat_conflict")
			},
		},
		suite.Test{
			ID: "v1/heat/move-order", Since: "1.4.0",
			Title: "A move that is both too small and a heat conflict is 409 cage_too_small",
			Rule:  "Move errors: `409 cage_occupied`, `409 cage_too_small`, `409 heat_conflict`, checked in that order.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "small")
				placeIn(t, readyDog(t, intactMale)["id"], cage(room, 1))
				d := readyDog(t, heatFemale)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 2)["id"]}), 409, "cage_too_small")
			},
		},
		suite.Test{
			ID: "v1/heat/move-within-own-room", Since: "1.4.0",
			Title: "A female in heat can move to another cage in her own room",
			Rule:  "A dog in its own room is not in conflict with itself.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				d := readyDog(t, heatFemale)
				placeIn(t, d["id"], cage(room, 1))
				t.Status(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 2)["id"]}), 200)
			},
		},
		suite.Test{
			ID: "v1/heat/auto-skips-room", Since: "1.4.0",
			Title: "Automatic placement doesn't put a female in heat in a room with an intact male",
			Rule:  heatRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, readyDog(t, intactMale)["id"], cage(room, 1))
				d := readyDog(t, heatFemale)
				v := checkIn(t, d["id"], nil)
				t.True(nil, "the female is placed outside the room with the intact male", v["room_id"] != room["id"],
					"another room", "room "+show(room["id"]))
			},
		},
		suite.Test{
			ID: "v1/heat/set-while-sharing", Since: "1.4.0",
			Title: "Putting a checked-in female into heat while an intact male shares her room is 409 heat_conflict",
			Rule:  "Setting `in_heat` to `true` on a checked-in dog whose room holds an intact male fails with `409 heat_conflict`; move one of the dogs first.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, readyDog(t, intactMale)["id"], cage(room, 1))
				d := readyDog(t, coolFemale)
				placeIn(t, d["id"], cage(room, 2))
				t.Error(t.Do("PUT", dogPath(d["id"])+"/heat", obj{"in_heat": true}), 409, "heat_conflict")
				in := dogInput(obj{"name": d["name"], "sex": "female", "neutered": false, "in_heat": true})
				t.Error(t.Do("PUT", dogPath(d["id"]), in), 409, "heat_conflict")
			},
		},
	)
}

func badHeat(slug, what string, over obj) suite.Test {
	return suite.Test{
		ID: "v1/heat/rejects-" + slug, Since: "1.4.0",
		Title: "Registering " + what + " is 400 validation_failed",
		Rule:  inHeatRule,
		Run: func(t *suite.T) {
			t.Error(t.Do("POST", "/dogs", dogInput(over)), 400, "validation_failed")
		},
	}
}

// heatPlacement checks a dog into a room already holding another; code ""
// means the check-in must succeed.
func heatPlacement(slug string, first, second obj, code string) suite.Test {
	title := "Placing a dog next to another is allowed: " + slug
	if code != "" {
		title = "Placing a dog next to another is 409 " + code + ": " + slug
	}
	return suite.Test{
		ID: "v1/heat/check-in-" + slug, Since: "1.4.0",
		Title: title,
		Rule:  heatRule,
		Run: func(t *suite.T) {
			room := createRoom(t, "large", "large")
			placeIn(t, readyDog(t, first)["id"], cage(room, 1))
			d := readyDog(t, second)
			body := obj{"cage_id": cage(room, 2)["id"]}
			if code == "" {
				checkIn(t, d["id"], body)
				return
			}
			t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", body), 409, code)
		},
	}
}
