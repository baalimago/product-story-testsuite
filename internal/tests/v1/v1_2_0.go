package v1

import (
	"fmt"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	cageSizeRule  = "`small` fits dogs with `weight_kg` up to and including 10, `medium` up to and including 25, `large` any weight and dogs whose weight is unknown. A larger cage always fits a smaller dog."
	autoPlaceRule = "Automatic choice picks, among free cages the dog fits in, the smallest size, then the room created earliest, then the lowest cage number."
	placementRule = "`cage_id` given: that cage is used. If `room_id` is also given the cage must be in that room. Only `room_id` given: a cage in that room is chosen automatically."
	checkInErrors = "Errors, checked in this order: 404 not_found, 400 invalid_placement, 409 already_checked_in, 409 vaccination_missing, 409 cage_occupied, 409 cage_too_small, 409 room_full, 409 no_cage_available."
	moveRule      = "Moves the dog to `cage_id`. The visit stays open and its `cage_id` and `room_id` are updated. Errors: 404 not_found, 400 invalid_placement, 409 not_checked_in, 409 cage_occupied, 409 cage_too_small, checked in that order."
)

func init() {
	add(
		// ---- rooms -------------------------------------------------------
		suite.Test{
			ID: "v1/rooms/create/returns-room", Since: "1.2.0",
			Title: "POST /rooms returns 201 with cages numbered from 1 in the order given, all free",
			Rule:  "Cages are numbered from 1 in the order given. `dog_id` is the dog in the cage, or `null` if free.",
			Run: func(t *suite.T) {
				name := uniq("Room")
				r := t.Do("POST", "/rooms", obj{"name": name, "cages": []any{obj{"size": "large"}, obj{"size": "small"}, obj{"size": "medium"}}})
				t.Status(r, 201)
				room := r.Obj(t)
				t.Equal(r, "the room echoes its name", name, room["name"])
				id, _ := room["id"].(string)
				t.Equal(r, "Location header points at the new room", "/rooms/"+id, r.Header.Get("Location"))
				var got []any
				cages, _ := room["cages"].([]any)
				for _, c := range cages {
					m, _ := c.(obj)
					got = append(got, []any{m["number"], m["size"], m["dog_id"]})
				}
				want := []any{[]any{1, "large", nil}, []any{2, "small", nil}, []any{3, "medium", nil}}
				t.Equal(r, "cages are numbered 1, 2, 3 in the order given, with dog_id null", want, got)
			},
		},
		suite.Test{
			ID: "v1/rooms/create/name-taken", Since: "1.2.0",
			Title: "A room name that is taken, in any letter case, is 409 room_name_taken",
			Rule:  "Room names must be unique (case-insensitive); a duplicate gives `409 room_name_taken`.",
			Run: func(t *suite.T) {
				name := uniq("Kennel")
				t.Status(t.Do("POST", "/rooms", obj{"name": name, "cages": []any{obj{"size": "small"}}}), 201)
				t.Error(t.Do("POST", "/rooms", obj{"name": strings.ToUpper(name), "cages": []any{obj{"size": "small"}}}), 409, "room_name_taken")
			},
		},
		badRoom("no-cages", "no cages", obj{"name": "x", "cages": []any{}}),
		badRoom("bad-size", "an unknown cage size", obj{"name": "x", "cages": []any{obj{"size": "huge"}}}),
		badRoom("empty-name", "an empty name", obj{"name": "", "cages": []any{obj{"size": "small"}}}),
		suite.Test{
			ID: "v1/rooms/get/unknown-404", Since: "1.2.0",
			Title: "GET /rooms/{room_id} for an unknown room is 404 not_found",
			Rule:  "Unknown resources are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("GET", roomPath("does-not-exist"), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/rooms/list/summary", Since: "1.2.0",
			Title: "GET /rooms lists rooms oldest first with cage_count and free_cage_count",
			Rule:  "All rooms, ordered by `created_at` ascending. Not paginated.",
			Run: func(t *suite.T) {
				a := createRoom(t, "large", "large", "small")
				b := createRoom(t, "medium")
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(a, 1))
				r := t.Do("GET", "/rooms", nil)
				t.Status(r, 200)
				var all []obj
				for _, it := range r.Arr(t) {
					if m, ok := it.(obj); ok {
						all = append(all, m)
					}
				}
				ia, ib := indexOf(ids(all), a["id"].(string)), indexOf(ids(all), b["id"].(string))
				t.Require(r, "both new rooms are listed", ia >= 0 && ib >= 0, "both listed", fmt.Sprintf("positions %d and %d", ia, ib))
				t.True(r, "rooms are listed oldest first", ia < ib, "the older room first", "the newer room first")
				t.Equal(r, "cage_count counts every cage", 3, all[ia]["cage_count"])
				t.Equal(r, "free_cage_count leaves out occupied cages", 2, all[ia]["free_cage_count"])
			},
		},
		suite.Test{
			ID: "v1/rooms/delete/empty", Since: "1.2.0",
			Title: "Deleting an empty room is 204 and the room is gone",
			Rule:  "`DELETE /rooms/{room_id}` deletes a room and its cages.",
			Run: func(t *suite.T) {
				room := createRoom(t, "small")
				t.Status(t.Do("DELETE", roomPath(room["id"]), nil), 204)
				t.Error(t.Do("GET", roomPath(room["id"]), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/rooms/delete/occupied-409", Since: "1.2.0",
			Title: "Deleting a room with a dog in it is 409 room_occupied",
			Rule:  "Fails with `409 room_occupied` while any cage in the room holds a dog.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(room, 2))
				t.Error(t.Do("DELETE", roomPath(room["id"]), nil), 409, "room_occupied")
				checkOut(t, d["id"])
				t.Status(t.Do("DELETE", roomPath(room["id"]), nil), 204)
			},
		},

		// ---- placement at check-in ---------------------------------------
		suite.Test{
			ID: "v1/placement/cage-id", Since: "1.2.0",
			Title: "Checking in with cage_id puts the dog in that cage",
			Rule:  placementRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				d := readyDog(t, nil)
				want := cage(room, 2)
				v := placeIn(t, d["id"], want)
				t.Equal(nil, "the visit records the requested cage", want["id"], v["cage_id"])
				t.Equal(nil, "the visit records the cage's room", room["id"], v["room_id"])
				r, after := getRoom(t, room["id"])
				t.Equal(r, "the room shows the dog in cage 2", d["id"], cage(after, 2)["dog_id"])
				t.Equal(r, "cage 1 stays free", nil, cage(after, 1)["dog_id"])
			},
		},
		suite.Test{
			ID: "v1/placement/location", Since: "1.2.0",
			Title: "GET /dogs/{dog_id}/location returns the room and cage of a checked-in dog",
			Rule:  "Returns the room and cage of a checked-in dog.",
			Run: func(t *suite.T) {
				room := createRoom(t, "medium", "large")
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(room, 2))
				r := t.Do("GET", dogPath(d["id"])+"/location", nil)
				t.Status(r, 200)
				loc := r.Obj(t)
				want := obj{"dog_id": d["id"], "room_id": room["id"], "room_name": room["name"], "cage_id": cage(room, 2)["id"], "cage_number": 2}
				for k, v := range want {
					t.Equal(r, "location `"+k+"`", v, loc[k])
				}
			},
		},
		suite.Test{
			ID: "v1/placement/location-not-in", Since: "1.2.0",
			Title: "The location of a dog that isn't checked in is 404 not_checked_in",
			Rule:  "A dog that is not checked in has no location: this returns `404` with code `not_checked_in`, which is distinct from `not_found` (no such dog).",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				t.Error(t.Do("GET", dogPath(d["id"])+"/location", nil), 404, "not_checked_in")
				t.Error(t.Do("GET", dogPath("does-not-exist")+"/location", nil), 404, "not_found")
			},
		},
		autoPick("small-dog", 5, 3),
		autoPick("medium-dog", 20, 2),
		autoPick("unknown-weight", nil, 1),
		autoPick("boundary-10kg", 10, 3),
		autoPick("boundary-25kg", 25, 2),
		suite.Test{
			ID: "v1/placement/room-full", Since: "1.2.0",
			Title: "Checking into a room with no free cage the dog fits is 409 room_full",
			Rule:  checkInErrors,
			Run: func(t *suite.T) {
				room := createRoom(t, "small", "large")
				first := readyDog(t, nil)
				placeIn(t, first["id"], cage(room, 2))
				big := readyDog(t, obj{"weight_kg": 20})
				t.Error(t.Do("POST", dogPath(big["id"])+"/check-in", obj{"room_id": room["id"]}), 409, "room_full")
			},
		},
		suite.Test{
			ID: "v1/placement/cage-occupied", Since: "1.2.0",
			Title: "Checking into a cage that holds another dog is 409 cage_occupied",
			Rule:  checkInErrors,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				placeIn(t, readyDog(t, nil)["id"], cage(room, 1))
				d := readyDog(t, nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_occupied")
			},
		},
		tooSmall("heavy-in-medium", 30, "medium"),
		tooSmall("unknown-in-small", nil, "small"),
		tooSmall("just-over-small", 10.1, "small"),
		suite.Test{
			ID: "v1/placement/bigger-cage-fits", Since: "1.2.0",
			Title: "A small dog can be put in a large cage",
			Rule:  cageSizeRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				d := readyDog(t, obj{"weight_kg": 3})
				placeIn(t, d["id"], cage(room, 1))
			},
		},
		badPlacement("unknown-cage", func(t *suite.T, room obj) obj { return obj{"cage_id": "no-such-cage"} }),
		badPlacement("unknown-room", func(t *suite.T, room obj) obj { return obj{"room_id": "no-such-room"} }),
		badPlacement("cage-in-other-room", func(t *suite.T, room obj) obj {
			other := createRoom(t, "large")
			return obj{"room_id": room["id"], "cage_id": cage(other, 1)["id"]}
		}),
		suite.Test{
			ID: "v1/placement/order-vaccination-before-cage", Since: "1.2.0",
			Title: "An unvaccinated dog asking for an occupied cage gets vaccination_missing, not cage_occupied",
			Rule:  checkInErrors,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				placeIn(t, readyDog(t, nil)["id"], cage(room, 1))
				d := createDog(t, nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "vaccination_missing")
			},
		},
		suite.Test{
			ID: "v1/placement/order-placement-before-conflict", Since: "1.2.0",
			Title: "A checked-in dog asking for an unknown cage gets 400 invalid_placement, not already_checked_in",
			Rule:  checkInErrors,
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", obj{"cage_id": "no-such-cage"}), 400, "invalid_placement")
			},
		},
		suite.Test{
			ID: "v1/placement/check-out-frees-cage", Since: "1.2.0",
			Title: "Check-out frees the cage and the closed visit keeps its room and cage",
			Rule:  "`room_id`/`cage_id` on a visit: current room and cage while open; the last room and cage once closed.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(room, 1))
				v := checkOut(t, d["id"])
				t.Equal(nil, "the closed visit keeps its cage_id", cage(room, 1)["id"], v["cage_id"])
				t.Equal(nil, "the closed visit keeps its room_id", room["id"], v["room_id"])
				r, after := getRoom(t, room["id"])
				t.Equal(r, "the cage is free after check-out", nil, cage(after, 1)["dog_id"])
				placeIn(t, readyDog(t, nil)["id"], cage(room, 1))
			},
		},

		// ---- move ----------------------------------------------------------
		suite.Test{
			ID: "v1/move/to-free-cage", Since: "1.2.0",
			Title: "Moving a dog updates the open visit, its location and both cages",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				a := createRoom(t, "large")
				b := createRoom(t, "large")
				d := readyDog(t, nil)
				opened := placeIn(t, d["id"], cage(a, 1))
				r := t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(b, 1)["id"]})
				t.Status(r, 200)
				v := r.Obj(t)
				t.Equal(r, "move returns the same open visit", opened["id"], v["id"])
				t.Equal(r, "the visit's cage_id is the new cage", cage(b, 1)["id"], v["cage_id"])
				t.Equal(r, "the visit's room_id is the new room", b["id"], v["room_id"])
				t.Equal(r, "the visit stays open", nil, v["checked_out_at"])
				r2, ra := getRoom(t, a["id"])
				t.Equal(r2, "the old cage is free", nil, cage(ra, 1)["dog_id"])
				r3 := t.Do("GET", dogPath(d["id"])+"/location", nil)
				t.Status(r3, 200)
				t.Equal(r3, "location shows the new cage", cage(b, 1)["id"], r3.Obj(t)["cage_id"])
			},
		},
		suite.Test{
			ID: "v1/move/same-cage", Since: "1.2.0",
			Title: "Moving a dog to the cage it is already in succeeds",
			Rule:  "Moving a dog to the cage it is already in succeeds and changes nothing.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(room, 1))
				r := t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 1)["id"]})
				t.Status(r, 200)
				t.Equal(r, "the dog stays in its cage", cage(room, 1)["id"], r.Obj(t)["cage_id"])
			},
		},
		suite.Test{
			ID: "v1/move/not-checked-in", Since: "1.2.0",
			Title: "Moving a dog that isn't checked in is 409 not_checked_in",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				d := readyDog(t, nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 1)["id"]}), 409, "not_checked_in")
			},
		},
		suite.Test{
			ID: "v1/move/unknown-cage", Since: "1.2.0",
			Title: "Moving a dog to an unknown cage is 400 invalid_placement",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": "no-such-cage"}), 400, "invalid_placement")
			},
		},
		suite.Test{
			ID: "v1/move/occupied", Since: "1.2.0",
			Title: "Moving a dog into an occupied cage is 409 cage_occupied",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, readyDog(t, nil)["id"], cage(room, 1))
				d := readyDog(t, nil)
				placeIn(t, d["id"], cage(room, 2))
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_occupied")
			},
		},
		suite.Test{
			ID: "v1/move/too-small", Since: "1.2.0",
			Title: "Moving a dog into a cage it doesn't fit is 409 cage_too_small",
			Rule:  moveRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "small")
				d := readyDog(t, obj{"weight_kg": 18})
				placeIn(t, d["id"], cage(room, 1))
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{"cage_id": cage(room, 2)["id"]}), 409, "cage_too_small")
			},
		},
		suite.Test{
			ID: "v1/move/missing-cage-id", Since: "1.2.0",
			Title: "A move without cage_id is 400 validation_failed",
			Rule:  "`cage_id` is required.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/move", obj{}), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v1/placement/weight-change-keeps-cage", Since: "1.2.0",
			Title: "Changing a checked-in dog's weight does not move it",
			Rule:  "Placement is checked only at check-in and when moving a dog: changing a checked-in dog's weight does not move it.",
			Run: func(t *suite.T) {
				room := createRoom(t, "small")
				d := readyDog(t, obj{"weight_kg": 8})
				placeIn(t, d["id"], cage(room, 1))
				in := dogInput(obj{"name": d["name"], "weight_kg": 40})
				t.Status(t.Do("PUT", dogPath(d["id"]), in), 200)
				r := t.Do("GET", dogPath(d["id"])+"/location", nil)
				t.Status(r, 200)
				t.Equal(r, "the dog is still in its small cage", cage(room, 1)["id"], r.Obj(t)["cage_id"])
			},
		},
	)
}

// autoPick checks that with only room_id, the dog gets the smallest fitting
// free cage, lowest number first, in a room of [large, medium, small, small].
func autoPick(slug string, weight any, wantNumber int) suite.Test {
	return suite.Test{
		ID: "v1/placement/auto-" + slug, Since: "1.2.0",
		Title: fmt.Sprintf("With only room_id, a dog weighing %s gets cage %d of [large, medium, small, small]", show(weight), wantNumber),
		Rule:  placementRule + " " + autoPlaceRule + " " + cageSizeRule,
		Run: func(t *suite.T) {
			room := createRoom(t, "large", "medium", "small", "small")
			over := obj{}
			if weight != nil {
				over["weight_kg"] = weight
			}
			d := readyDog(t, over)
			v := checkIn(t, d["id"], obj{"room_id": room["id"]})
			t.Equal(nil, fmt.Sprintf("the dog is placed in cage %d", wantNumber), cage(room, wantNumber)["id"], v["cage_id"])
		},
	}
}

func tooSmall(slug string, weight any, size string) suite.Test {
	return suite.Test{
		ID: "v1/placement/too-small-" + slug, Since: "1.2.0",
		Title: fmt.Sprintf("A dog weighing %s asking for a %s cage is 409 cage_too_small", show(weight), size),
		Rule:  cageSizeRule,
		Run: func(t *suite.T) {
			room := createRoom(t, size)
			over := obj{}
			if weight != nil {
				over["weight_kg"] = weight
			}
			d := readyDog(t, over)
			t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_too_small")
		},
	}
}

func badPlacement(slug string, body func(t *suite.T, room obj) obj) suite.Test {
	return suite.Test{
		ID: "v1/placement/invalid-" + slug, Since: "1.2.0",
		Title: "Check-in with " + slug + " is 400 invalid_placement",
		Rule:  "`400 invalid_placement`: `room_id` or `cage_id` does not exist, or the cage is not in `room_id`.",
		Run: func(t *suite.T) {
			room := createRoom(t, "large")
			d := readyDog(t, nil)
			t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", body(t, room)), 400, "invalid_placement")
		},
	}
}

func badRoom(slug, what string, body obj) suite.Test {
	return suite.Test{
		ID: "v1/rooms/create/rejects-" + slug, Since: "1.2.0",
		Title: "Creating a room with " + what + " is 400 validation_failed",
		Rule:  "`name` is 1 to 100 characters; `cages` holds 1 to 200 cages of size `small`, `medium` or `large`.",
		Run: func(t *suite.T) {
			in := obj{"name": body["name"], "cages": body["cages"]}
			if in["name"] == "x" {
				in["name"] = uniq("Bad")
			}
			t.Error(t.Do("POST", "/rooms", in), 400, "validation_failed")
		},
	}
}
