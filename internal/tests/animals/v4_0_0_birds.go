package animals

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	birdRule    = "Birds are registered under `/birds`. A bird has a required `flightless` (boolean) and no `neutered`."
	closedRule  = "A bird that is not `flightless` must be in a cage that is `closed` (`409 cage_not_closed`), on every night. Any other animal may be in a closed cage too. It is checked after `cage_too_small` and before the rules about who shares a room."
	catBirdRule = "A cat and a bird may never share a room (`409 compatibility_conflict`). Dogs and birds may."
	birds       = "4.0.0"
)

func birdTest(id, title, rule string, run func(t *suite.T)) suite.Test {
	return suite.Test{ID: "v4/birds/" + id, Since: birds, Title: title, Rule: rule, Run: run}
}

func init() {
	suite.Add(
		birdTest("create", "Registering a bird returns 201 with flightless, no neutered and a Location header", birdRule, func(t *suite.T) {
			in := animalInput("bird", obj{"flightless": true})
			r := postAnimal(t, in)
			t.Status(r, 201)
			b := tag(t, r.Obj(t), "bird")
			t.Equal(r, "the bird echoes `flightless`", true, b["flightless"])
			t.Equal(r, "the bird echoes `name`", in["name"], b["name"])
			for _, k := range []string{"neutered", "dog_friendly", "cat_friendly", "in_heat"} {
				_, present := b[k]
				t.True(r, "a bird has no `"+k+"` field", !present, "no "+k, k+": "+show(b[k]))
			}
			t.Equal(r, "Location header is the bird's URL", animalPath(t, b["id"]), r.Header.Get("Location"))
			r2, got := getAnimal(t, b["id"])
			t.Equal(r2, "reading the bird by its id returns it", in["name"], got["name"])
		}),
		birdTest("rejects-neutered", "Registering a bird with neutered is 400 validation_failed", birdRule, func(t *suite.T) {
			t.Error(postAnimal(t, animalInput("bird", obj{"neutered": true})), 400, "validation_failed")
		}),
		birdTest("rejects-no-flightless", "Registering a bird without flightless is 400 validation_failed", birdRule, func(t *suite.T) {
			t.Error(postAnimal(t, animalInput("bird", obj{"flightless": nil})), 400, "validation_failed")
		}),
		suite.Test{
			ID: "v4/birds/separate-register", Since: birds, Until: "5.0.0",
			Title: "A bird is not a cat or a dog: its id is 404 under /cats and /dogs",
			Rule:  "A bird's id is never also a dog's or a cat's id.",
			Run: func(t *suite.T) {
				b := createAnimal(t, "bird", nil)
				id := url.PathEscape(fmt.Sprint(b["id"]))
				t.Error(t.Do("GET", "/cats/"+id, nil), 404, "not_found")
				t.Error(t.Do("GET", "/dogs/"+id, nil), 404, "not_found")
				t.Error(t.Do("GET", "/birds/"+url.PathEscape(fmt.Sprint(createAnimal(t, "cat", nil)["id"])), nil), 404, "not_found")
			},
		},
		birdTest("put", "Replacing a bird changes flightless", birdRule, func(t *suite.T) {
			b := createAnimal(t, "bird", nil)
			r := putAnimal(t, b["id"], animalInput("bird", obj{"name": b["name"], "flightless": true}))
			t.Status(r, 200)
			t.Equal(r, "the bird is now flightless", true, r.Obj(t)["flightless"])
		}),
		birdTest("filter-flightless", "Listing birds with flightless=true|false filters them", "`GET /birds?flightless=...`: only birds whose `flightless` equals the given value.", func(t *suite.T) {
			yes := createAnimal(t, "bird", obj{"flightless": true})["id"]
			no := createAnimal(t, "bird", nil)["id"]
			q := url.Values{"flightless": {"true"}}
			got, r := listAnimals(t, "bird", q)
			t.True(r, "flightless=true includes a flightless bird", has(got, yes), "included", "missing")
			t.True(r, "flightless=true excludes a bird that flies", !has(got, no), "excluded", "included")
			got, r = listAnimals(t, "bird", url.Values{"flightless": {"false"}})
			t.True(r, "flightless=false includes a bird that flies", has(got, no), "included", "missing")
			t.True(r, "flightless=false excludes a flightless bird", !has(got, yes), "excluded", "included")
		}),
		birdTest("owner", "An owner's birds are listed under the owner, and an owner with a bird can't be removed", "An owner's birds are at `/owners/{owner_id}/birds`. An owner who still has animals can't be removed (`409 owner_has_animals`).", func(t *suite.T) {
			o := createOwner(t, "Bird Person", phone())
			b := of(t, "bird", o["id"], nil)
			items, last := listAll(t, ownerAnimalsPath(t, o["id"], "bird"), nil)
			t.Equal(last, "the owner's one bird", []string{fmt.Sprint(b["id"])}, ids(items))
			t.Error(t.Do("DELETE", ownerPath(o["id"]), nil), 409, "owner_has_animals")
		}),
		birdTest("import", "An import of birds imports the good lines and rejects a line with neutered", birdRule+" "+importRule, func(t *suite.T) {
			own := obj{"name": "Importer", "phone": phone()}
			r, res := importLines(t, "bird",
				line(t, animalInput("bird", obj{"owner": own})),
				line(t, animalInput("bird", obj{"owner": own, "neutered": true})),
				line(t, animalInput("bird", obj{"owner": own, "flightless": true})),
			)
			t.Equal(r, "two lines imported", 2, res["imported"])
			t.Equal(r, "one line rejected", 1, res["rejected"])
		}),
		birdTest("audit", "A bird's audit entries have entity bird", "A bird's audit entries have entity `bird`.", func(t *suite.T) {
			b := createAnimal(t, "bird", nil)
			es, last := audit(t, entity(t, b["id"]), b["id"])
			t.Equal(last, "one create entry for the bird", []any{"create"}, actions(es))
		}),

		// ---- vaccinations ----------------------------------------------------
		birdVaccine("bird-polyomavirus", "bird", "polyomavirus", 201),
		birdVaccine("bird-rabies", "bird", "rabies", 400),
		birdVaccine("dog-polyomavirus", "dog", "polyomavirus", 400),
		birdVaccine("cat-polyomavirus", "cat", "polyomavirus", 400),
		birdTest("vaccinated", "A bird with a current polyomavirus record is vaccinated, and its record has bird_id", "Birds need one vaccination, `polyomavirus`.", func(t *suite.T) {
			b := createAnimal(t, "bird", nil)
			r, got := getAnimal(t, b["id"])
			t.Equal(r, "a bird without records is not vaccinated", false, got["vaccinated"])
			v := addVaccination(t, b["id"], "polyomavirus", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			t.Equal(nil, "the record refers to the bird only", b["id"], ref(t, v))
			t.Equal(nil, "the record's `"+refKey(t, b["id"])+"`", b["id"], v[refKey(t, b["id"])])
			r, got = getAnimal(t, b["id"])
			t.Equal(r, "a bird with polyomavirus is vaccinated", true, got["vaccinated"])
		}),
		birdTest("unvaccinated-booking", "Booking a bird without polyomavirus is 409 vaccination_missing with missing: [polyomavirus]", "Birds need one vaccination, `polyomavirus`.", func(t *suite.T) {
			room := createRoom(t, "large//closed")
			b := createAnimal(t, "bird", nil)
			r := t.Do("POST", "/reservations", nights(0, 2).body(t, b["id"], obj{"cage_id": cage(room, 1)["id"]}))
			t.Error(r, 409, "vaccination_missing")
			t.Equal(r, "`missing` lists polyomavirus", []any{"polyomavirus"}, r.Obj(t)["missing"])
		}),

		// ---- cages -----------------------------------------------------------
		birdTest("cage-closed", "A cage's closed defaults to false and echoes what was given; cages can be for birds only", "Cages can be restricted to `bird`, and have `closed` (boolean, default `false`).", func(t *suite.T) {
			room := createRoom(t, "small", "small/bird/closed", "large//closed")
			var closed, species []any
			for i := 1; i <= 3; i++ {
				closed = append(closed, cage(room, i)["closed"])
				species = append(species, cage(room, i)["species"])
			}
			t.Equal(nil, "closed is false, true, true", []any{false, true, true}, closed)
			t.Equal(nil, "species are any, bird, any", []any{"any", "bird", "any"}, species)
		}),
		birdTest("booking", "A bird that flies is booked into a closed cage; the reservation, the room and its location name it as bird_id", closedRule, func(t *suite.T) {
			room := createRoom(t, "small//closed", "small")
			b := ready(t, "bird", obj{"weight_kg": 0.4})
			s := nights(0, 2)
			res := reserveIn(t, b["id"], cage(room, 1), s)
			t.Equal(nil, "the reservation refers to the bird only", b["id"], ref(t, res))
			t.Equal(nil, "the reservation's `"+refKey(t, b["id"])+"`", b["id"], res[refKey(t, b["id"])])
			r := t.Do("GET", roomPath(room["id"])+"?date="+date(s.start), nil)
			t.Status(r, 200)
			t.Equal(r, "the room shows the bird in cage 1", b["id"], ref(t, cage(r.Obj(t), 1)))
			r2 := t.Do("GET", animalPath(t, b["id"])+"/location?date="+date(s.start), nil)
			t.Status(r2, 200)
			t.Equal(r2, "the bird's location is cage 1", 1, r2.Obj(t)["cage_number"])
			got, last := listAll(t, "/reservations", url.Values{refKey(t, b["id"]): {fmt.Sprint(b["id"])}})
			t.Equal(last, "the bird's reservations", []string{fmt.Sprint(res["id"])}, ids(got))
		}),
		birdTest("open-cage", "A bird that flies can't be booked into a cage that isn't closed: 409 cage_not_closed", closedRule, func(t *suite.T) {
			room := createRoom(t, "small", "small//closed")
			b := ready(t, "bird", obj{"weight_kg": 0.4})
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, b["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_not_closed")
		}),
		birdTest("flightless-open-cage", "A flightless bird may be in a cage that isn't closed, and a dog in a closed one", closedRule, func(t *suite.T) {
			room := createRoom(t, "small", "large//closed")
			reserveIn(t, ready(t, "bird", obj{"flightless": true, "weight_kg": 0.4})["id"], cage(room, 1), nights(0, 2))
			reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 2), nights(0, 2))
		}),
		birdTest("order", "A heavy bird that flies in a small open cage is cage_too_small; next to a cat in an open cage it is cage_not_closed", closedRule, func(t *suite.T) {
			small := createRoom(t, "small")
			heavy := ready(t, "bird", obj{"weight_kg": 12})
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, heavy["id"], obj{"cage_id": cage(small, 1)["id"]})), 409, "cage_too_small")
			room := createRoom(t, "large", "large")
			s := nights(0, 2)
			reserveIn(t, ready(t, "cat", nil)["id"], cage(room, 1), s)
			b := ready(t, "bird", nil)
			t.Error(t.Do("POST", "/reservations", s.body(t, b["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "cage_not_closed")
		}),
		birdTest("wrong-species", "A dog can't be booked into a cage for birds, nor a bird into one for cats: 409 cage_wrong_species", "A cage restricted to one species takes only that species (`409 cage_wrong_species`).", func(t *suite.T) {
			room := createRoom(t, "large/bird/closed", "large/cat/closed")
			d, b := ready(t, "dog", nil), ready(t, "bird", nil)
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, d["id"], obj{"cage_id": cage(room, 1)["id"]})), 409, "cage_wrong_species")
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, b["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "cage_wrong_species")
		}),
		birdTest("auto-closed", "Automatic placement puts a bird that flies in the closed cage, not the smaller open one", "Automatic placement chooses among cages that satisfy every rule for the whole stay.", func(t *suite.T) {
			room := createRoom(t, "small", "medium//closed")
			b := ready(t, "bird", obj{"weight_kg": 0.3})
			res := reserve(t, b["id"], nights(0, 2), obj{"room_id": room["id"]})
			t.Equal(nil, "the bird is in the closed cage", cage(room, 2)["id"], resCage(t, res))
			other := ready(t, "bird", nil)
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, other["id"], obj{"room_id": room["id"]})), 409, "room_full")
		}),
		catBird("bird-joins-cat", "cat", "bird"),
		catBird("cat-joins-bird", "bird", "cat"),
		birdTest("friendly-cat-still-no", "Even a dog-friendly cat can't share a room with a flightless bird", catBirdRule, func(t *suite.T) {
			room := createRoom(t, "large", "large")
			s := nights(0, 2)
			reserveIn(t, ready(t, "bird", obj{"flightless": true, "weight_kg": 0.4})["id"], cage(room, 1), s)
			c := ready(t, "cat", obj{"dog_friendly": true})
			t.Error(t.Do("POST", "/reservations", s.body(t, c["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "compatibility_conflict")
			reserveIn(t, c["id"], cage(room, 2), s.shift(2, 2))
		}),
		birdTest("dog-and-bird", "A dog and a bird may share a room", catBirdRule, func(t *suite.T) {
			room := createRoom(t, "large//closed", "large")
			s := nights(0, 2)
			reserveIn(t, ready(t, "bird", nil)["id"], cage(room, 1), s)
			reserveIn(t, ready(t, "dog", nil)["id"], cage(room, 2), s)
		}),
		birdTest("move", "A move of a bird that flies into an open cage is 409 cage_not_closed; into a closed one it gets a second segment", closedRule+" Rules 3 to 9 must hold on every moved night.", func(t *suite.T) {
			room := createRoom(t, "small//closed", "small", "small//closed")
			b := ready(t, "bird", obj{"weight_kg": 0.4})
			s := nights(0, 3)
			res := reserveIn(t, b["id"], cage(room, 1), s)
			from := date(s.start.AddDate(0, 0, 1))
			t.Error(move(t, res["id"], obj{"from": from, "cage_id": cage(room, 2)["id"]}), 409, "cage_not_closed")
			after := moved(t, res["id"], obj{"from": from, "cage_id": cage(room, 3)["id"]})
			segs, _ := after["segments"].([]any)
			t.Equal(nil, "the bird's stay has two segments", 2, len(segs))
			t.Equal(nil, "the moved reservation still refers to the bird", b["id"], ref(t, after))
		}),
		birdTest("sibling-discount", "A bird on the same nights as the owner's dog gets the 10% discount", "10% when another animal of the same owner has a reservation on any of the same nights.", func(t *suite.T) {
			o := createOwner(t, "Mixed Flock", phone())
			d := of(t, "dog", o["id"], nil)
			b := of(t, "bird", o["id"], nil)
			vaccinate(t, d)
			vaccinate(t, b)
			room := createRoom(t, "large", "large//closed")
			s := nights(0, 2)
			reserveIn(t, d["id"], cage(room, 1), s)
			res := reserveIn(t, b["id"], cage(room, 2), s)
			t.Equal(nil, "the bird's stay has 10% off", 10, field(res["price"], "discount_percent"))
		}),
		birdTest("has-reservations", "A bird with a reservation can't be deleted: 409 has_reservations", "Animals with reservations can't be deleted (`409 has_reservations`).", func(t *suite.T) {
			room := createRoom(t, "large//closed")
			b := ready(t, "bird", nil)
			reserveIn(t, b["id"], cage(room, 1), nights(0, 2))
			t.Error(t.Do("DELETE", animalPath(t, b["id"]), nil), 409, "has_reservations")
		}),
		birdTest("owner-login", "An owner reads their own bird with their login, and another owner's bird is 404", "`owner` may only read their own animals.", func(t *suite.T) {
			o, _, _, tok := ownerLogin(t)
			mine := of(t, "bird", o["id"], nil)
			theirs := createAnimal(t, "bird", obj{"owner": obj{"name": "Someone Else", "phone": phone()}})
			t.Status(t.DoWith("GET", animalPath(t, mine["id"]), nil, bearer(tok)), 200)
			t.Error(t.DoWith("GET", animalPath(t, theirs["id"]), nil, bearer(tok)), 404, "not_found")
			path := animalsPath(t, "bird") + "?limit=100"
			if unified(t) {
				path += "&species=bird"
			}
			r := t.DoWith("GET", path, nil, bearer(tok))
			t.Status(r, 200)
			items, _ := r.Obj(t)["items"].([]any)
			t.Equal(r, "the owner's list of birds holds their bird only", 1, len(items))
		}),
	)
}

func birdVaccine(slug, species, typ string, want int) suite.Test {
	what := "is accepted"
	if want != 201 {
		what = "is 400 validation_failed"
	}
	return birdTest("vaccine-"+slug, "A "+typ+" vaccination for a "+species+" "+what,
		"Birds need one vaccination, `polyomavirus`. It is not a type for dogs or cats, and `rabies` is not one for birds (`400 validation_failed`).",
		func(t *suite.T) {
			a := createAnimal(t, species, nil)
			r := t.Do("POST", animalPath(t, a["id"])+"/vaccinations", obj{"type": typ, "administered_on": "2026-01-10", "expires_on": "2029-01-10"})
			if want == 201 {
				t.Status(r, 201)
				return
			}
			t.Error(r, 400, "validation_failed")
		})
}

// catBird books first into cage 1 and then joiner into cage 2 of a room of closed cages.
func catBird(slug, first, joiner string) suite.Test {
	return birdTest(slug, "A cat and a bird sharing a room is 409 compatibility_conflict: "+slug, catBirdRule, func(t *suite.T) {
		room := createRoom(t, "large//closed", "large//closed")
		s := nights(0, 3)
		reserveIn(t, ready(t, first, nil)["id"], cage(room, 1), s)
		a := ready(t, joiner, nil)
		t.Error(t.Do("POST", "/reservations", s.shift(1, 1).body(t, a["id"], obj{"cage_id": cage(room, 2)["id"]})), 409, "compatibility_conflict")
		reserveIn(t, a["id"], cage(room, 2), s.shift(3, 3))
	})
}
