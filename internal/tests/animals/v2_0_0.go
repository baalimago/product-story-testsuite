package animals

import (
	"net/url"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	problemRule  = "Errors use `application/problem+json` (RFC 9457) with `type` `urn:kennel:problem:<code>`, `title`, `status` (the HTTP status repeated) and `code`."
	speciesRule  = "Cages have a `species` restriction (`dog`, `cat` or `any`, default `any`). Placing an animal in a cage for another species is `409 cage_wrong_species`."
	catVaccRule  = "Dogs need `rabies`, `dhpp` and `bordetella`; cats need `rabies` and `fvrcp`. A vaccination's `type` must be one the animal's species uses; any other is `400 validation_failed`."
	animalIDRule = "Every object that refers to an animal has both `dog_id` and `cat_id`: exactly one of them is set and the other is `null`."
	registerRule = "Dogs and cats are each registered, read and listed under their own URL."
)

func init() {
	suite.Add(
		// ---- the register --------------------------------------------------
		suite.Test{
			ID: "v2/animals/create/dog", Since: "2.0.0",
			Title: "Registering a dog returns 201 with the dog and a Location header",
			Rule:  "Registering an animal returns `201` with the animal and a `Location` header with its URL.",
			Run: func(t *suite.T) {
				in := animalInput("dog", obj{"notes": "barks at the postman"})
				r := postAnimal(t, in)
				t.Status(r, 201)
				a := r.Obj(t)
				for k, want := range wire(t, in) {
					if k == "owner" {
						shown, _ := ownerOf(t, a).(obj)
						given, _ := in["owner"].(obj)
						t.Equal(r, "the dog shows its owner's name", given["name"], shown["name"])
						t.Equal(r, "the dog shows its owner's number", []any{given["phone"]}, phonesOf(t, shown))
						continue
					}
					t.Equal(r, "the dog echoes `"+k+"`", want, a[k])
				}
				t.Equal(r, "Location header is the dog's URL", animalPath(t, a["id"]), r.Header.Get("Location"))
			},
		},
		suite.Test{
			ID: "v2/animals/create/cat", Since: "2.0.0",
			Title: "Registering a cat returns 201; a cat has no in_heat field and can be read back",
			Rule:  registerRule + " Cats have no `in_heat` field.",
			Run: func(t *suite.T) {
				in := animalInput("cat", obj{"sex": "female", "neutered": false})
				r := postAnimal(t, in)
				t.Status(r, 201)
				a := r.Obj(t)
				if unified(t) {
					t.Equal(r, "the cat has species cat", "cat", a["species"])
				}
				_, present := a["in_heat"]
				t.True(r, "a cat has no in_heat field", !present, "no in_heat", "in_heat: "+show(a["in_heat"]))
				r2, got := getAnimal(t, a["id"])
				t.Equal(r2, "reading the cat by its id returns it", in["name"], got["name"])
				t.Equal(r, "Location header is the cat's URL", animalPath(t, a["id"]), r.Header.Get("Location"))
			},
		},
		suite.Test{
			ID: "v2/animals/separate-registers", Since: "2.0.0", Until: "5.0.0",
			Title: "A cat is not a dog: its id is 404 under /dogs, and a dog's is 404 under /cats",
			Rule:  "Dogs are registered under `/dogs` and cats under `/cats`.",
			Run: func(t *suite.T) {
				cat := createAnimal(t, "cat", nil)
				dog := createAnimal(t, "dog", nil)
				t.Error(t.Do("GET", "/dogs/"+url.PathEscape(cat["id"].(string)), nil), 404, "not_found")
				t.Error(t.Do("GET", "/cats/"+url.PathEscape(dog["id"].(string)), nil), 404, "not_found")
				t.True(nil, "a dog and a cat never share an id", cat["id"] != dog["id"], "different ids", show(cat["id"]))
			},
		},
		suite.Test{
			ID: "v2/animals/delete", Since: "2.0.0",
			Title: "Deleting a cat is 204 and the cat is gone",
			Rule:  "`DELETE` on an animal's URL removes it from the register.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				t.Status(t.Do("DELETE", animalPath(t, a["id"]), nil), 204)
				t.Error(t.Do("GET", animalPath(t, a["id"]), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v2/animals/list/species", Since: "2.0.0",
			Title: "The list of cats holds cats and no dogs",
			Rule:  registerRule,
			Run: func(t *suite.T) {
				cat := createAnimal(t, "cat", nil)
				dog := createAnimal(t, "dog", nil)
				got, r := listAnimals(t, "cat", nil)
				t.True(r, "the cats include a cat", has(got, cat["id"]), "included", "missing")
				t.True(r, "the cats exclude a dog", !has(got, dog["id"]), "excluded", "included")
			},
		},
		suite.Test{
			ID: "v2/animals/list/paginated", Since: "2.0.0",
			Title: "Listing dogs with limit=2 returns a page of 2 and a cursor",
			Rule:  "Returns animals ordered by `created_at` ascending, one page at a time; `next_cursor` is `null` only on the last page.",
			Run: func(t *suite.T) {
				for i := 0; i < 3; i++ {
					createAnimal(t, "dog", nil)
				}
				r := t.Do("GET", animalsPath(t, "dog")+"?limit=2", nil)
				t.Status(r, 200)
				body := r.Obj(t)
				items, _ := body["items"].([]any)
				t.Equal(r, "a page holds `limit` animals", 2, len(items))
				_, ok := body["next_cursor"].(string)
				t.True(r, "next_cursor is a string when more animals exist", ok, "a cursor", show(body["next_cursor"]))
			},
		},

		// ---- problem+json ----------------------------------------------------
		suite.Test{
			ID: "v2/errors/problem-json", Since: "2.0.0",
			Title: "A 404 is application/problem+json with type, title, status and code",
			Rule:  problemRule,
			Run: func(t *suite.T) {
				r := t.Do("GET", animalPath(t, "does-not-exist"), nil)
				t.Error(r, 404, "not_found")
				ct := r.Header.Get("Content-Type")
				t.True(r, "Content-Type is application/problem+json", strings.HasPrefix(ct, "application/problem+json"), "application/problem+json", ct)
				p := r.Obj(t)
				t.Equal(r, "`type` is urn:kennel:problem:<code>", "urn:kennel:problem:not_found", p["type"])
				t.Equal(r, "`status` repeats the HTTP status", 404, p["status"])
				title, _ := p["title"].(string)
				t.True(r, "`title` is a non-empty string", title != "", "a title", show(p["title"]))
				_, old := p["error"]
				t.True(r, "the 1.x `error` field is gone (it is `code` now)", !old, "no `error`", "error: "+show(p["error"]))
			},
		},
		suite.Test{
			ID: "v2/errors/invalid-params", Since: "2.0.0",
			Title: "A validation error lists the offending field in invalid_params",
			Rule:  "Validation errors list the offending fields in `invalid_params`, one entry per offending field, with `name` (e.g. `owner.phone`) and `reason`.",
			Run: func(t *suite.T) {
				r := postAnimal(t, animalInput("cat", obj{"name": ""}))
				t.Error(r, 400, "validation_failed")
				params, _ := r.Obj(t)["invalid_params"].([]any)
				var names []any
				for _, p := range params {
					if m, ok := p.(obj); ok {
						names = append(names, m["name"])
					}
				}
				found := false
				for _, n := range names {
					found = found || n == "name"
				}
				t.True(r, "invalid_params names the `name` field", found, `an entry with name "name"`, show(names))
			},
		},

		// ---- vaccinations ----------------------------------------------------
		vaccineType("cat-fvrcp", "cat", "fvrcp", 201),
		vaccineType("cat-dhpp", "cat", "dhpp", 400),
		vaccineType("dog-fvrcp", "dog", "fvrcp", 400),
		vaccineType("dog-dhpp", "dog", "dhpp", 201),
		suite.Test{
			ID: "v2/vaccinations/cat-vaccinated", Since: "2.0.0",
			Title: "A cat with current rabies and fvrcp is vaccinated",
			Rule:  "Cats need `rabies` and `fvrcp`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				addVaccination(t, a["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				r, got := getAnimal(t, a["id"])
				t.Equal(r, "a cat with only rabies is not vaccinated", false, got["vaccinated"])
				addVaccination(t, a["id"], "fvrcp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				r, got = getAnimal(t, a["id"])
				t.Equal(r, "a cat with rabies and fvrcp is vaccinated", true, got["vaccinated"])
			},
		},
		suite.Test{
			ID: "v2/vaccinations/animal-id", Since: "2.0.0",
			Title: "A vaccination record refers to its animal",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				v := addVaccination(t, a["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				t.Equal(nil, "the record's `"+refKey(t, a["id"])+"` is the dog", a["id"], v[refKey(t, a["id"])])
				t.Equal(nil, "the record refers to one animal only", a["id"], ref(t, v))
			},
		},

		// ---- rooms -------------------------------------------------------------
		suite.Test{
			ID: "v2/rooms/cage-species", Since: "2.0.0",
			Title: "A cage's species defaults to any and echoes what was given",
			Rule:  "A cage's `species` defaults to `any`.",
			Run: func(t *suite.T) {
				room := createRoom(t, "small", "small/cat", "large/dog")
				var got []any
				for i := 1; i <= 3; i++ {
					got = append(got, cage(room, i)["species"])
				}
				t.Equal(nil, "cage species are any, cat, dog", []any{"any", "cat", "dog"}, got)
			},
		},

		// ---- check-in (until 3.0.0) -----------------------------------------
		suite.Test{
			ID: "v2/visits/check-in/cat", Since: "2.0.0", Until: visits,
			Title: "A vaccinated cat checks in; the visit refers to the cat",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				a := ready(t, "cat", nil)
				v := checkIn(t, a["id"], nil)
				t.Equal(nil, "the visit's `cat_id` is the cat and its `dog_id` is null", a["id"], ref(t, v))
				t.Equal(nil, "the visit's `cat_id` is the cat", a["id"], v[refKey(t, a["id"])])
				r, got := getAnimal(t, a["id"])
				t.Equal(r, "the cat shows checked_in: true", true, got["checked_in"])
			},
		},
		suite.Test{
			ID: "v2/visits/check-in/cat-missing-fvrcp", Since: "2.0.0", Until: visits,
			Title: "A cat without fvrcp is refused with 409 vaccination_missing and missing: [fvrcp]",
			Rule:  "Cats need `rabies` and `fvrcp`. `details.missing` is now `missing`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				addVaccination(t, a["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				createRoom(t, "large")
				r := t.Do("POST", animalPath(t, a["id"])+"/check-in", nil)
				t.Error(r, 409, "vaccination_missing")
				t.Equal(r, "the top-level `missing` lists fvrcp", []any{"fvrcp"}, r.Obj(t)["missing"])
			},
		},
		suite.Test{
			ID: "v2/visits/check-in/dog-missing", Since: "2.0.0", Until: visits,
			Title: "A dog without bordetella gets missing: [bordetella] at the top level",
			Rule:  "`details.missing` is now `missing`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				for _, typ := range []string{"rabies", "dhpp"} {
					addVaccination(t, a["id"], typ, today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				}
				createRoom(t, "large")
				r := t.Do("POST", animalPath(t, a["id"])+"/check-in", nil)
				t.Error(r, 409, "vaccination_missing")
				t.Equal(r, "the top-level `missing` lists bordetella", []any{"bordetella"}, r.Obj(t)["missing"])
			},
		},
		wrongSpecies("cat-in-dog-cage", "cat", "large/dog"),
		wrongSpecies("dog-in-cat-cage", "dog", "large/cat"),
		suite.Test{
			ID: "v2/placement/species-before-size", Since: "2.0.0", Until: visits,
			Title: "A heavy dog asking for a small cat cage gets cage_wrong_species, not cage_too_small",
			Rule:  "Check-in errors: ... `409 cage_occupied`, `409 cage_wrong_species`, `409 cage_too_small` ..., checked in that order.",
			Run: func(t *suite.T) {
				room := createRoom(t, "small/cat")
				a := ready(t, "dog", obj{"weight_kg": 30})
				t.Error(t.Do("POST", animalPath(t, a["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
			},
		},
		autoSpecies("cat", 1),
		autoSpecies("dog", 2),
		suite.Test{
			ID: "v2/placement/location-not-in-409", Since: "2.0.0", Until: visits,
			Title: "The location of an animal that isn't checked in is now 409 not_checked_in",
			Rule:  "The location of an animal that is not checked in is now `409 not_checked_in` (it was `404`).",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				t.Error(t.Do("GET", animalPath(t, a["id"])+"/location", nil), 409, "not_checked_in")
			},
		},
		suite.Test{
			ID: "v2/placement/location", Since: "2.0.0", Until: visits,
			Title: "The location of a checked-in cat names its room and cage, and the cat",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "medium/cat")
				a := ready(t, "cat", obj{"weight_kg": 4})
				placeIn(t, a["id"], cage(room, 2))
				r := t.Do("GET", animalPath(t, a["id"])+"/location", nil)
				t.Status(r, 200)
				loc := r.Obj(t)
				t.Equal(r, "the location's `cat_id` is the cat and its `dog_id` is null", a["id"], ref(t, loc))
				t.Equal(r, "location cage_number", 2, loc["cage_number"])
				r2, after := getRoom(t, room["id"])
				t.Equal(r2, "the room shows the cat in cage 2 as `cat_id`", a["id"], cage(after, 2)[refKey(t, a["id"])])
				t.Equal(r2, "cage 2 holds one animal", a["id"], ref(t, cage(after, 2)))
				t.Equal(r2, "cage 1 is free: no dog and no cat", nil, ref(t, cage(after, 1)))
			},
		},
		suite.Test{
			ID: "v2/visits/delete-checked-in", Since: "2.0.0", Until: visits,
			Title: "Deleting a checked-in animal is 409 animal_checked_in",
			Rule:  "An animal that is currently checked in cannot be deleted (`409`, code `animal_checked_in`).",
			Run: func(t *suite.T) {
				a := ready(t, "cat", nil)
				checkIn(t, a["id"], nil)
				t.Error(t.Do("DELETE", animalPath(t, a["id"]), nil), 409, "animal_checked_in")
			},
		},
		suite.Test{
			ID: "v2/visits/move-wrong-species", Since: "2.0.0", Until: visits,
			Title: "Moving a cat into a dog-only cage is 409 cage_wrong_species",
			Rule:  speciesRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large/dog")
				a := ready(t, "cat", nil)
				checkIn(t, a["id"], nil)
				t.Error(t.Do("POST", animalPath(t, a["id"])+"/move", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
			},
		},
		suite.Test{
			ID: "v2/visits/check-out", Since: "2.0.0", Until: visits,
			Title: "Check-out closes a cat's visit and frees its cage",
			Rule:  "Closes the animal's open visit.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large/cat")
				a := ready(t, "cat", nil)
				placeIn(t, a["id"], cage(room, 1))
				v := checkOut(t, a["id"])
				t.True(nil, "the closed visit has checked_out_at", v["checked_out_at"] != nil, "a timestamp", "null")
				r, after := getRoom(t, room["id"])
				t.Equal(r, "the cage is free again", nil, ref(t, cage(after, 1)))
			},
		},
		suite.Test{
			ID: "v2/heat/male-not-applicable", Since: "2.0.0", Until: visits,
			Title: "The heat shortcut for a male dog is 409 not_applicable",
			Rule:  "Calling it for a male dog fails with `409` and code `not_applicable`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", obj{"sex": "male", "neutered": false})
				t.Error(t.Do("PUT", animalPath(t, a["id"])+"/heat", obj{"in_heat": true}), 409, "not_applicable")
			},
		},
		suite.Test{
			ID: "v2/heat/dog-conflict", Since: "2.0.0", Until: visits,
			Title: "A dog in heat still can't share a room with an intact male dog",
			Rule:  "A dog in heat may not share a room with an intact male dog, in either direction.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				placeIn(t, ready(t, "dog", obj{"neutered": false})["id"], cage(room, 1))
				a := ready(t, "dog", obj{"sex": "female", "neutered": false, "in_heat": true})
				t.Error(t.Do("POST", animalPath(t, a["id"])+"/check-in", obj{"cage_id": cage(room, 2)["id"]}), 409, "heat_conflict")
			},
		},
		suite.Test{
			ID: "v2/heat/intact-tomcat-ok", Since: "2.0.0", Until: visits,
			Title: "An intact male cat is no heat conflict for a dog in heat",
			Rule:  "Heat applies to dogs only.",
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "large")
				catOver := obj{"neutered": false}
				if t.Version().AtLeast("2.1.0") {
					catOver["dog_friendly"] = true
				}
				placeIn(t, ready(t, "cat", catOver)["id"], cage(room, 1))
				over := obj{"sex": "female", "neutered": false, "in_heat": true}
				if t.Version().AtLeast("2.1.0") {
					over["cat_friendly"] = true
				}
				a := ready(t, "dog", over)
				placeIn(t, a["id"], cage(room, 2))
			},
		},
	)
}

func until(t suite.Test, v string) suite.Test {
	t.Until = v
	return t
}

func vaccineType(slug, species, typ string, want int) suite.Test {
	what := "is accepted"
	if want != 201 {
		what = "is 400 validation_failed"
	}
	return suite.Test{
		ID: "v2/vaccinations/type-" + slug, Since: "2.0.0",
		Title: "A " + typ + " vaccination for a " + species + " " + what,
		Rule:  catVaccRule,
		Run: func(t *suite.T) {
			a := createAnimal(t, species, nil)
			r := t.Do("POST", animalPath(t, a["id"])+"/vaccinations", obj{"type": typ, "administered_on": "2026-01-10", "expires_on": "2029-01-10"})
			if want == 201 {
				t.Status(r, 201)
				return
			}
			t.Error(r, 400, "validation_failed")
		},
	}
}

func wrongSpecies(slug, species, c string) suite.Test {
	return suite.Test{
		ID: "v2/placement/wrong-species-" + slug, Since: "2.0.0", Until: visits,
		Title: "Checking a " + species + " into a " + c + " cage is 409 cage_wrong_species",
		Rule:  speciesRule,
		Run: func(t *suite.T) {
			room := createRoom(t, c)
			a := ready(t, species, nil)
			t.Error(t.Do("POST", animalPath(t, a["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
		},
	}
}

// autoSpecies checks that automatic placement in a room of [small/cat,
// small/dog] honours the species restriction.
func autoSpecies(species string, want int) suite.Test {
	return suite.Test{
		ID: "v2/placement/auto-" + species, Since: "2.0.0", Until: visits,
		Title: "With only room_id, a small " + species + " gets the " + species + " cage of [small/cat, small/dog]",
		Rule:  "Automatic choice picks, among free cages the animal fits in (size and species), the smallest size, then the room created earliest, then the lowest cage number.",
		Run: func(t *suite.T) {
			room := createRoom(t, "small/cat", "small/dog")
			a := ready(t, species, obj{"weight_kg": 4})
			v := checkIn(t, a["id"], obj{"room_id": room["id"]})
			t.Equal(nil, "the animal is placed in the cage for its species", cage(room, want)["id"], v["cage_id"])
		},
	}
}
