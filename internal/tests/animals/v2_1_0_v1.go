package animals

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const v1CompatRule = "The friendliness rule holds for check-ins and moves through `/v1` too: a cage whose room would then hold a dog and a cat that may not share a room is `409 heat_conflict` there, and automatic placement skips such rooms."

func v1Dog(id any) string { return "/v1/dogs/" + url.PathEscape(fmt.Sprint(id)) }

func init() {
	suite.Add(
		suite.Test{
			ID: "v2/v1/put-keeps-cat-friendly", Since: "2.1.0", Until: "3.0.0",
			Title: "Replacing a dog through PUT /v1/dogs/{dog_id} keeps its cat_friendly",
			Rule:  "A dog replaced with `PUT /v1/dogs/{dog_id}` keeps every field the 1.x API doesn't know about.",
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", obj{"cat_friendly": true})
				body := obj{"name": "Renamed", "breed": "Beagle", "sex": "male", "neutered": true, "owner_id": d["owner_id"]}
				r := t.Do("PUT", v1Dog(d["id"]), body)
				t.Status(r, 200)
				r2, got := getAnimal(t, d["id"])
				t.Equal(r2, "the /v1 change took effect", "Renamed", got["name"])
				t.Equal(r2, "cat_friendly survives a /v1 replace", true, got["cat_friendly"])
			},
		},
		suite.Test{
			ID: "v2/v1/compat-cage", Since: "2.1.0", Until: visits,
			Title: "Checking a dog in through /v1 next to a cat that isn't dog friendly is 409 heat_conflict",
			Rule:  v1CompatRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "cat", obj{"dog_friendly": false})["id"], cage(room, 1))
				d := ready(t, "dog", obj{"cat_friendly": true})
				r := t.Do("POST", v1Dog(d["id"])+"/check-in", obj{"cage_id": cage(room, 2)["id"]})
				t.Status(r, 409)
				t.Equal(r, "the 1.x code for a room-sharing rule", "heat_conflict", r.Obj(t)["error"])
				r2 := t.Do("POST", v1Dog(d["id"])+"/check-in", obj{"room_id": room["id"]})
				t.Status(r2, 409)
				t.Equal(r2, "automatic placement skips the room", "room_full", r2.Obj(t)["error"])
			},
		},
		suite.Test{
			ID: "v2/v1/compat-unknown-dog", Since: "2.1.0", Until: visits,
			Title: "A dog whose cat_friendly is unknown can't join a dog-friendly cat through /v1 either",
			Rule:  v1CompatRule + " A dog whose `cat_friendly` is `null` (unknown) is treated as not cat friendly.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "cat", obj{"dog_friendly": true})["id"], cage(room, 1))
				r := t.Do("POST", "/v1/dogs", obj{"name": uniq("Old"), "breed": "Beagle", "sex": "male", "neutered": true,
					"owner": obj{"name": "V1 Owner", "phone": phone()}})
				t.Status(r, 201)
				d := r.Obj(t)
				vaccinate(t, obj{"id": d["id"], "species": "dog"})
				r2 := t.Do("POST", v1Dog(d["id"])+"/check-in", obj{"cage_id": cage(room, 2)["id"]})
				t.Status(r2, 409)
				t.Equal(r2, "the 1.x code for a room-sharing rule", "heat_conflict", r2.Obj(t)["error"])
			},
		},
	)
}
