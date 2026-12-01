package animals

import (
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	dogFriendlyRule = "A cat that is not dog friendly may not share a room with any dog, in either direction. Violations of an explicit placement are `409 compatibility_conflict`."
	pairRule        = "A dog and a cat may share a room only if the dog's `cat_friendly` is `true` and the cat's `dog_friendly` is `true`. A dog whose `cat_friendly` is `null` (unknown) is treated as not cat friendly for placement."
)

func init() {
	suite.Add(
		suite.Test{
			ID: "v2/friendly/cat-default-false", Since: "2.1.0",
			Title: "A cat registered without dog_friendly has dog_friendly: false",
			Rule:  "`dog_friendly` on cats defaults to `false`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				t.Equal(nil, "dog_friendly defaults to false", false, a["dog_friendly"])
			},
		},
		suite.Test{
			ID: "v2/friendly/cat-put-resets", Since: "2.1.0",
			Title: "PUT without dog_friendly resets a cat's dog_friendly to false",
			Rule:  "Omitting `dog_friendly` on `PUT` resets it to `false`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", obj{"dog_friendly": true})
				t.Equal(nil, "dog_friendly is stored", true, a["dog_friendly"])
				r := t.Do("PUT", animalPath(a["id"]), animalInput("cat", obj{"name": a["name"]}))
				t.Status(r, 200)
				t.Equal(r, "PUT without dog_friendly sets it to false", false, r.Obj(t)["dog_friendly"])
			},
		},
		suite.Test{
			ID: "v2/friendly/filter-dog-friendly", Since: "2.1.0",
			Title: "GET /animals?dog_friendly=true|false filters cats; dogs never match",
			Rule:  "Only cats whose `dog_friendly` matches. Dogs never match.",
			Run: func(t *suite.T) {
				yes := createAnimal(t, "cat", obj{"dog_friendly": true})["id"]
				no := createAnimal(t, "cat", obj{"dog_friendly": false})["id"]
				dog := createAnimal(t, "dog", nil)["id"]
				got, r := listAll(t, "/animals", url.Values{"dog_friendly": {"true"}})
				t.True(r, "dog_friendly=true includes a dog-friendly cat", has(got, yes), "included", "missing")
				t.True(r, "dog_friendly=true excludes an unfriendly cat", !has(got, no), "excluded", "included")
				t.True(r, "dog_friendly=true excludes dogs", !has(got, dog), "excluded", "included")
				got, r = listAll(t, "/animals", url.Values{"dog_friendly": {"false"}})
				t.True(r, "dog_friendly=false includes an unfriendly cat", has(got, no), "included", "missing")
				t.True(r, "dog_friendly=false excludes dogs", !has(got, dog), "excluded", "included")
			},
		},
		mixedRoom("unfriendly-cat-joins-dog", "2.1.0", obj{}, obj{"dog_friendly": false}, "cat", "compatibility_conflict"),
		mixedRoom("dog-joins-unfriendly-cat", "2.1.0", obj{}, obj{"dog_friendly": false}, "dog", "compatibility_conflict"),
		suite.Test{
			ID: "v2/friendly/2.1-friendly-cat-with-dog", Since: "2.1.0", Until: "2.2.0",
			Title: "A dog-friendly cat may share a room with a dog (2.1)",
			Rule:  dogFriendlyRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "dog", nil)["id"], cage(room, 1))
				placeIn(t, ready(t, "cat", obj{"dog_friendly": true})["id"], cage(room, 2))
			},
		},
		suite.Test{
			ID: "v2/friendly/cats-together", Since: "2.1.0", Until: visits,
			Title: "Two cats that aren't dog friendly may share a room",
			Rule:  "The rule is only about dogs and cats sharing a room.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "cat", nil)["id"], cage(room, 1))
				placeIn(t, ready(t, "cat", nil)["id"], cage(room, 2))
			},
		},
		suite.Test{
			ID: "v2/friendly/turn-unfriendly-while-sharing", Since: "2.1.0", Until: visits,
			Title: "Making a checked-in cat unfriendly while it shares a room with a dog is 409 compatibility_conflict",
			Rule:  "A change to `dog_friendly` on a checked-in animal that would break the rule in its current room fails with `409 compatibility_conflict`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "dog", friendlyDog(t))["id"], cage(room, 1))
				c := ready(t, "cat", obj{"dog_friendly": true})
				placeIn(t, c["id"], cage(room, 2))
				t.Error(t.Do("PUT", animalPath(c["id"]), animalInput("cat", obj{"name": c["name"], "dog_friendly": false})), 409, "compatibility_conflict")
			},
		},
		suite.Test{
			ID: "v2/friendly/auto-skips-room", Since: "2.1.0", Until: visits,
			Title: "Automatic placement with room_id doesn't put an unfriendly cat with a dog",
			Rule:  "Automatic placement skips rooms that would break it; `409 room_full` when no free cage in `room_id` fits the animal.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "dog", nil)["id"], cage(room, 1))
				c := ready(t, "cat", nil)
				r := t.Do("POST", animalPath(c["id"])+"/check-in", obj{"room_id": room["id"]})
				t.True(r, "the cat is not placed in the room with the dog", r.Status != 201, "a refusal", "201 Created")
			},
		},

		// ---- 2.2.0: dogs have a say too --------------------------------------
		suite.Test{
			ID: "v2/friendly/dog-default-null", Since: "2.2.0",
			Title: "A dog registered without cat_friendly has cat_friendly: null",
			Rule:  "`cat_friendly` on dogs: `null` means unknown, and is the default.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				v, present := a["cat_friendly"]
				t.True(nil, "cat_friendly is present and null", present && v == nil, "null", show(v))
			},
		},
		suite.Test{
			ID: "v2/friendly/dog-put-keeps", Since: "2.2.0",
			Title: "PUT without cat_friendly keeps a dog's cat_friendly",
			Rule:  "`PUT /animals/{animal_id}` no longer clears a dog's `cat_friendly` when the field is omitted.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", obj{"cat_friendly": true})
				r := t.Do("PUT", animalPath(a["id"]), animalInput("dog", obj{"name": a["name"], "breed": nil}))
				t.Status(r, 200)
				got := r.Obj(t)
				t.Equal(r, "cat_friendly is kept when omitted", true, got["cat_friendly"])
				t.Equal(r, "other omitted fields are still cleared", nil, got["breed"])
			},
		},
		suite.Test{
			ID: "v2/friendly/dog-put-sets", Since: "2.2.0",
			Title: "PUT with cat_friendly false sets it",
			Rule:  "`cat_friendly` is writable with `PUT`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", obj{"cat_friendly": true})
				r := t.Do("PUT", animalPath(a["id"]), animalInput("dog", obj{"name": a["name"], "cat_friendly": false}))
				t.Status(r, 200)
				t.Equal(r, "cat_friendly is now false", false, r.Obj(t)["cat_friendly"])
			},
		},
		suite.Test{
			ID: "v2/friendly/filter-cat-friendly", Since: "2.2.0",
			Title: "GET /animals?cat_friendly=true|false filters dogs; unknown matches neither, cats never",
			Rule:  "Only dogs whose `cat_friendly` equals the given value. Dogs with `null` match neither `true` nor `false`. Cats never match.",
			Run: func(t *suite.T) {
				yes := createAnimal(t, "dog", obj{"cat_friendly": true})["id"]
				no := createAnimal(t, "dog", obj{"cat_friendly": false})["id"]
				unknown := createAnimal(t, "dog", nil)["id"]
				cat := createAnimal(t, "cat", obj{"dog_friendly": true})["id"]
				got, r := listAll(t, "/animals", url.Values{"cat_friendly": {"true"}})
				t.True(r, "cat_friendly=true includes a cat-friendly dog", has(got, yes), "included", "missing")
				t.True(r, "cat_friendly=true excludes a dog with null", !has(got, unknown), "excluded", "included")
				t.True(r, "cat_friendly=true excludes cats", !has(got, cat), "excluded", "included")
				got, r = listAll(t, "/animals", url.Values{"cat_friendly": {"false"}})
				t.True(r, "cat_friendly=false includes a dog with false", has(got, no), "included", "missing")
				t.True(r, "cat_friendly=false excludes a dog with null", !has(got, unknown), "excluded", "included")
				t.True(r, "cat_friendly=false excludes a cat-friendly dog", !has(got, yes), "excluded", "included")
			},
		},
		mixedRoom("both-friendly", "2.2.0", obj{"cat_friendly": true}, obj{"dog_friendly": true}, "cat", ""),
		mixedRoom("unknown-dog", "2.2.0", obj{}, obj{"dog_friendly": true}, "cat", "compatibility_conflict"),
		mixedRoom("unfriendly-dog", "2.2.0", obj{"cat_friendly": false}, obj{"dog_friendly": true}, "dog", "compatibility_conflict"),
		suite.Test{
			ID: "v2/friendly/dog-turns-unfriendly", Since: "2.2.0", Until: visits,
			Title: "Making a checked-in dog not cat friendly while it shares a room with a cat is 409 compatibility_conflict",
			Rule:  "A change to `dog_friendly` or `cat_friendly` on a checked-in animal that would break the rule in its current room fails with `409 compatibility_conflict`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "cat", obj{"dog_friendly": true})["id"], cage(room, 1))
				d := ready(t, "dog", obj{"cat_friendly": true})
				placeIn(t, d["id"], cage(room, 2))
				t.Error(t.Do("PUT", animalPath(d["id"]), animalInput("dog", obj{"name": d["name"], "cat_friendly": false})), 409, "compatibility_conflict")
			},
		},
	)
}

// friendlyDog is what a dog needs to share a room with a friendly cat at
// this version.
func friendlyDog(t *suite.T) obj {
	if t.Version().AtLeast("2.2.0") {
		return obj{"cat_friendly": true}
	}
	return obj{}
}

// mixedRoom puts a dog and a cat in one room; joiner is the species placed
// second. code "" means it must be allowed.
func mixedRoom(slug, since string, dog, cat obj, joiner, code string) suite.Test {
	title := "A dog and a cat may share a room: " + slug
	if code != "" {
		title = "A dog and a cat sharing a room is 409 " + code + ": " + slug
	}
	return suite.Test{
		ID: "v2/friendly/mixed-" + slug, Since: since, Until: visits,
		Title: title,
		Rule:  pairRule,
		Run: func(t *suite.T) {
			room := createRoom(t, "large", "large")
			first, second := "dog", "cat"
			firstOver, secondOver := dog, cat
			if joiner == "dog" {
				first, second = "cat", "dog"
				firstOver, secondOver = cat, dog
			}
			placeIn(t, ready(t, first, firstOver)["id"], cage(room, 1))
			a := ready(t, second, secondOver)
			body := obj{"cage_id": cage(room, 2)["id"]}
			if code == "" {
				checkIn(t, a["id"], body)
				return
			}
			t.Error(t.Do("POST", animalPath(a["id"])+"/check-in", body), 409, code)
		},
	}
}
