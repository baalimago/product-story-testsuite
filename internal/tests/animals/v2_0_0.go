package animals

import (
	"net/url"
	"strings"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	problemRule  = "Errors use `application/problem+json` (RFC 9457) with `type` `urn:kennel:problem:<code>`, `title`, `status` (the HTTP status repeated) and `code`."
	speciesRule  = "Cages have a `species` restriction (`dog`, `cat` or `any`, default `any`). Placing an animal in a cage for the other species is `409 cage_wrong_species`."
	catVaccRule  = "Dogs need `rabies`, `dhpp` and `bordetella`; cats need `rabies` and `fvrcp`. The `type` must be one the animal's species uses; any other is `400 validation_failed`."
	animalIDRule = "All `/dogs` URLs are now `/animals`, and `dog_id` is now `animal_id` everywhere."
)

func init() {
	suite.Add(
		// ---- the register --------------------------------------------------
		suite.Test{
			ID: "v2/animals/create/dog", Since: "2.0.0",
			Title: "POST /animals registers a dog with species dog and a Location header",
			Rule:  "`POST /animals` returns `201` with the animal and a `Location` header `/animals/{animal_id}`.",
			Run: func(t *suite.T) {
				in := animalInput("dog", obj{"notes": "barks at the postman"})
				r := t.Do("POST", "/animals", in)
				t.Status(r, 201)
				a := r.Obj(t)
				for _, k := range []string{"species", "name", "breed", "sex", "neutered", "owner", "notes"} {
					t.Equal(r, "the dog echoes `"+k+"`", in[k], a[k])
				}
				id, _ := a["id"].(string)
				t.Equal(r, "Location header points at /animals/{animal_id}", "/animals/"+id, r.Header.Get("Location"))
			},
		},
		suite.Test{
			ID: "v2/animals/create/cat", Since: "2.0.0",
			Title: "POST /animals registers a cat, which has no in_heat field",
			Rule:  "Every animal has a `species` (`dog` or `cat`). Cats have no `in_heat` field.",
			Run: func(t *suite.T) {
				in := animalInput("cat", obj{"sex": "female", "neutered": false})
				r := t.Do("POST", "/animals", in)
				t.Status(r, 201)
				a := r.Obj(t)
				t.Equal(r, "the cat has species cat", "cat", a["species"])
				_, present := a["in_heat"]
				t.True(r, "a cat has no in_heat field", !present, "no in_heat", "in_heat: "+show(a["in_heat"]))
				r2, got := getAnimal(t, a["id"])
				t.Equal(r2, "GET /animals/{animal_id} returns the cat", in["name"], got["name"])
			},
		},
		badAnimal("no-species", "without species", obj{"species": nil}, "dog"),
		badAnimal("bad-species", "with species bird", obj{"species": "bird"}, "dog"),
		// 3.0.0 makes in_heat read-only and drops the prose rule, so the
		// rejection is only specified before it.
		until(badAnimal("cat-in-heat", "a cat with in_heat", obj{"in_heat": false, "sex": "female", "neutered": false}, "cat"), visits),
		suite.Test{
			ID: "v2/animals/put/species-immutable", Since: "2.0.0",
			Title: "Changing an animal's species with PUT is 409 species_immutable",
			Rule:  "`species` cannot change: a different `species` fails with `409` and code `species_immutable`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				t.Error(t.Do("PUT", animalPath(a["id"]), animalInput("cat", obj{"name": a["name"]})), 409, "species_immutable")
				r, got := getAnimal(t, a["id"])
				t.Equal(r, "the animal is still a dog", "dog", got["species"])
			},
		},
		suite.Test{
			ID: "v2/animals/delete", Since: "2.0.0",
			Title: "DELETE /animals/{animal_id} is 204 and the animal is gone",
			Rule:  "`DELETE /animals/{animal_id}` removes an animal from the register.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				t.Status(t.Do("DELETE", animalPath(a["id"]), nil), 204)
				t.Error(t.Do("GET", animalPath(a["id"]), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v2/animals/list/species", Since: "2.0.0",
			Title: "GET /animals?species=cat lists only cats",
			Rule:  "`GET /animals?species=...` lists only that species. Filters combine with AND.",
			Run: func(t *suite.T) {
				cat := createAnimal(t, "cat", nil)
				dog := createAnimal(t, "dog", nil)
				got, r := listAll(t, "/animals", url.Values{"species": {"cat"}})
				t.True(r, "species=cat includes a cat", has(got, cat["id"]), "included", "missing")
				t.True(r, "species=cat excludes a dog", !has(got, dog["id"]), "excluded", "included")
				for _, a := range got {
					if a["species"] != "cat" {
						t.True(r, "every animal returned for species=cat is a cat", false, "cat", show(a["species"]))
						break
					}
				}
			},
		},
		suite.Test{
			ID: "v2/animals/list/paginated", Since: "2.0.0",
			Title: "GET /animals?limit=2 returns a page of 2 and a cursor",
			Rule:  "Returns animals ordered by `created_at` ascending, one page at a time; `next_cursor` is `null` only on the last page.",
			Run: func(t *suite.T) {
				for i := 0; i < 3; i++ {
					createAnimal(t, "dog", nil)
				}
				r := t.Do("GET", "/animals?limit=2", nil)
				t.Status(r, 200)
				body := r.Obj(t)
				items, _ := body["items"].([]any)
				t.Equal(r, "a page holds `limit` animals", 2, len(items))
				_, ok := body["next_cursor"].(string)
				t.True(r, "next_cursor is a string when more animals exist", ok, "a cursor", show(body["next_cursor"]))
			},
		},
		suite.Test{
			ID: "v2/animals/dogs-removed", Since: "2.0.0",
			Title: "GET /dogs is gone (404)",
			Rule:  "`/dogs` and everything under it is removed.",
			Run: func(t *suite.T) {
				t.Status(t.Do("GET", "/dogs", nil), 404)
			},
		},

		// ---- problem+json ----------------------------------------------------
		suite.Test{
			ID: "v2/errors/problem-json", Since: "2.0.0",
			Title: "A 404 is application/problem+json with type, title, status and code",
			Rule:  problemRule,
			Run: func(t *suite.T) {
				r := t.Do("GET", animalPath("does-not-exist"), nil)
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
				r := t.Do("POST", "/animals", animalInput("cat", obj{"name": ""}))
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
			Title: "A vaccination record carries animal_id",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				a := createAnimal(t, "dog", nil)
				v := addVaccination(t, a["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				t.Equal(nil, "the record's animal_id is the animal", a["id"], v["animal_id"])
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
			Title: "A vaccinated cat checks in; the visit has animal_id",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				a := ready(t, "cat", nil)
				v := checkIn(t, a["id"], nil)
				t.Equal(nil, "the visit's animal_id is the cat", a["id"], v["animal_id"])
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
				r := t.Do("POST", animalPath(a["id"])+"/check-in", nil)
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
				r := t.Do("POST", animalPath(a["id"])+"/check-in", nil)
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
				t.Error(t.Do("POST", animalPath(a["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
			},
		},
		autoSpecies("cat", 1),
		autoSpecies("dog", 2),
		suite.Test{
			ID: "v2/placement/location-not-in-409", Since: "2.0.0", Until: visits,
			Title: "The location of an animal that isn't checked in is now 409 not_checked_in",
			Rule:  "`GET /animals/{animal_id}/location` for an animal that is not checked in is now `409 not_checked_in` (it was `404`).",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", nil)
				t.Error(t.Do("GET", animalPath(a["id"])+"/location", nil), 409, "not_checked_in")
			},
		},
		suite.Test{
			ID: "v2/placement/location", Since: "2.0.0", Until: visits,
			Title: "The location of a checked-in cat names its room and cage, with animal_id",
			Rule:  animalIDRule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large", "medium/cat")
				a := ready(t, "cat", obj{"weight_kg": 4})
				placeIn(t, a["id"], cage(room, 2))
				r := t.Do("GET", animalPath(a["id"])+"/location", nil)
				t.Status(r, 200)
				loc := r.Obj(t)
				t.Equal(r, "location animal_id", a["id"], loc["animal_id"])
				t.Equal(r, "location cage_number", 2, loc["cage_number"])
				r2, after := getRoom(t, room["id"])
				t.Equal(r2, "the room shows the cat in cage 2 as animal_id", a["id"], cage(after, 2)["animal_id"])
			},
		},
		suite.Test{
			ID: "v2/visits/delete-checked-in", Since: "2.0.0", Until: visits,
			Title: "Deleting a checked-in animal is 409 animal_checked_in",
			Rule:  "`dog_checked_in` is now `animal_checked_in`.",
			Run: func(t *suite.T) {
				a := ready(t, "cat", nil)
				checkIn(t, a["id"], nil)
				t.Error(t.Do("DELETE", animalPath(a["id"]), nil), 409, "animal_checked_in")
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
				t.Error(t.Do("POST", animalPath(a["id"])+"/move", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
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
				t.Equal(r, "the cage is free again", nil, cage(after, 1)["animal_id"])
			},
		},
		suite.Test{
			ID: "v2/heat/cat-not-applicable", Since: "2.0.0", Until: visits,
			Title: "PUT /animals/{animal_id}/heat for a cat is 409 not_applicable",
			Rule:  "Calling it for a male dog or for a cat fails with `409` and code `not_applicable`.",
			Run: func(t *suite.T) {
				a := createAnimal(t, "cat", obj{"sex": "female", "neutered": false})
				t.Error(t.Do("PUT", animalPath(a["id"])+"/heat", obj{"in_heat": true}), 409, "not_applicable")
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
				t.Error(t.Do("POST", animalPath(a["id"])+"/check-in", obj{"cage_id": cage(room, 2)["id"]}), 409, "heat_conflict")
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

func badAnimal(slug, what string, over obj, species string) suite.Test {
	return suite.Test{
		ID: "v2/animals/create/rejects-" + slug, Since: "2.0.0",
		Title: "Registering an animal " + what + " is 400 validation_failed",
		Rule:  "Every animal has a `species` (`dog` or `cat`). Cats have no `in_heat`; sending it for a cat is `400 validation_failed`.",
		Run: func(t *suite.T) {
			t.Error(t.Do("POST", "/animals", animalInput(species, over)), 400, "validation_failed")
		},
	}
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
			r := t.Do("POST", animalPath(a["id"])+"/vaccinations", obj{"type": typ, "administered_on": "2026-01-10", "expires_on": "2029-01-10"})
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
			t.Error(t.Do("POST", animalPath(a["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]}), 409, "cage_wrong_species")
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
