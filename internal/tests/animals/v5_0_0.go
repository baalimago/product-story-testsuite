package animals

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	oneRule     = "Every animal is registered under `/animals` and has a `species` (`dog`, `cat` or `bird`), which cannot change (`409 species_immutable`). A missing or unknown `species` is `400 validation_failed`."
	animalIDOne = "`dog_id`, `cat_id` and `bird_id` are now `animal_id`, everywhere."
	upRule5     = "Every dog, cat and bird keeps its id and is an animal with that `species`. Whatever had one of `dog_id`, `cat_id` and `bird_id` set has that id as its `animal_id`. Audit entries from before 5.0.0 stay as they were, with entity `dog`, `cat` or `bird`; entries made from 5.0.0 on have entity `animal`."
	one         = "5.0.0"
)

func oneTest(id, title, rule string, run func(t *suite.T)) suite.Test {
	return suite.Test{ID: "v5/animals/" + id, Since: one, Title: title, Rule: rule, Run: run}
}

func init() {
	suite.Add(
		oneTest("species", "A dog, a cat and a bird registered under /animals each show their species and their own fields", oneRule+" Each species keeps its own fields and rules.", func(t *suite.T) {
			d := createAnimal(t, "dog", nil)
			c := createAnimal(t, "cat", obj{"sex": "female", "neutered": true})
			b := createAnimal(t, "bird", obj{"flightless": true})
			for _, a := range []obj{d, c, b} {
				r, got := getAnimal(t, a["id"])
				t.Equal(r, "the animal's species", kindOf(a["id"]), got["species"])
			}
			_, friendly := d["cat_friendly"]
			t.True(nil, "a male dog has in_heat: null and a cat_friendly field", d["in_heat"] == nil && friendly, "in_heat: null and cat_friendly", show(d))
			t.Equal(nil, "the cat is neutered", true, c["neutered"])
			t.Equal(nil, "the cat has dog_friendly", false, c["dog_friendly"])
			t.Equal(nil, "the bird has flightless", true, b["flightless"])
			_, n := b["neutered"]
			t.True(nil, "the bird has no neutered field", !n, "no neutered", show(b["neutered"]))
		}),
		oneTest("rejects-no-species", "Registering an animal without species is 400 validation_failed", oneRule, func(t *suite.T) {
			t.Error(t.Do("POST", "/animals", wire(t, animalInput("dog", obj{"species": nil}))), 400, "validation_failed")
		}),
		oneTest("rejects-unknown-species", "Registering a rabbit is 400 validation_failed", oneRule, func(t *suite.T) {
			t.Error(t.Do("POST", "/animals", wire(t, animalInput("dog", obj{"species": "rabbit"}))), 400, "validation_failed")
		}),
		oneTest("rejects-other-species-field", "A dog with flightless, and a bird with neutered, are 400 validation_failed", "Each species keeps its own fields and rules.", func(t *suite.T) {
			t.Error(t.Do("POST", "/animals", wire(t, animalInput("dog", obj{"flightless": true}))), 400, "validation_failed")
			t.Error(t.Do("POST", "/animals", wire(t, animalInput("bird", obj{"neutered": true}))), 400, "validation_failed")
		}),
		oneTest("species-immutable", "Changing an animal's species with PUT is 409 species_immutable", oneRule, func(t *suite.T) {
			a := createAnimal(t, "dog", nil)
			t.Error(putAnimal(t, a["id"], animalInput("cat", obj{"name": a["name"]})), 409, "species_immutable")
			r, got := getAnimal(t, a["id"])
			t.Equal(r, "the animal is still a dog", "dog", got["species"])
		}),
		oneTest("list-together", "GET /animals lists an owner's dog, cat and bird together in the order they were registered, a page at a time", "`GET /animals`: without `species`, every species is listed together, ordered by `created_at`.", func(t *suite.T) {
			o := createOwner(t, "Ark", phone())
			var want []string
			for _, sp := range []string{"cat", "bird", "dog", "bird", "cat"} {
				want = append(want, fmt.Sprint(of(t, sp, o["id"], nil)["id"]))
			}
			items, last := listAll(t, "/animals", url.Values{"owner_id": {fmt.Sprint(o["id"])}, "limit": {"2"}})
			t.Equal(last, "the owner's animals of every species, oldest first", want, ids(items))
			items, last = listAll(t, ownerPath(o["id"])+"/animals", url.Values{"limit": {"2"}})
			t.Equal(last, "the same under the owner", want, ids(items))
			items, last = listAll(t, "/animals", url.Values{"owner_id": {fmt.Sprint(o["id"])}, "species": {"bird"}})
			t.Equal(last, "species=bird keeps the two birds", []string{want[1], want[3]}, ids(items))
		}),
		oneTest("filters-by-species-field", "The filters dog_friendly, cat_friendly and flightless only match the species that has the field", "The filters `in_heat`, `cat_friendly`, `dog_friendly` and `flightless` only ever match the species that has the field.", func(t *suite.T) {
			o := createOwner(t, "Filters", phone())
			d := of(t, "dog", o["id"], nil)
			c := of(t, "cat", o["id"], nil)
			b := of(t, "bird", o["id"], nil)
			for _, f := range []struct {
				query string
				want  any
			}{{"dog_friendly", c["id"]}, {"flightless", b["id"]}, {"cat_friendly", nil}} {
				items, last := listAll(t, "/animals", url.Values{"owner_id": {fmt.Sprint(o["id"])}, f.query: {"false"}})
				want := []string{}
				if f.want != nil {
					want = []string{fmt.Sprint(f.want)}
				}
				t.Equal(last, f.query+"=false among a dog (cat_friendly unknown), a cat and a bird", want, ids(items))
			}
			_ = d
		}),
		oneTest("old-registers-removed", "/dogs, /cats and /birds are gone (404)", "`/dogs`, `/cats` and `/birds`, and everything under them, are removed.", func(t *suite.T) {
			a := createAnimal(t, "cat", nil)
			for _, p := range []string{"/dogs", "/cats", "/birds", "/cats/" + url.PathEscape(fmt.Sprint(a["id"])), ownerPath(ownerID(t, a)) + "/cats"} {
				t.Status(t.Do("GET", p, nil), 404)
			}
		}),
		oneTest("import-mixed", "One import takes dogs, cats and birds, and rejects a line without species", oneRule+" "+importRule, func(t *suite.T) {
			ph := phone()
			own := obj{"name": "Importer", "phone": ph}
			noSpecies := wire(t, animalInput("dog", obj{"owner": own, "species": nil}))
			r := t.DoWith("POST", "/animals/import", line(t, animalInput("bird", obj{"owner": own}))+"\n"+mustJSON(noSpecies)+"\n"+
				line(t, animalInput("cat", obj{"owner": own, "sex": "female"}))+"\n"+line(t, animalInput("dog", obj{"owner": own})), map[string]string{"Content-Type": ndjson})
			t.Status(r, 200)
			res := r.Obj(t)
			t.Equal(r, "three lines imported", 3, res["imported"])
			t.Equal(r, "one line rejected", 1, res["rejected"])
			owners, _ := listAll(t, "/owners", url.Values{"phone": {ph}})
			t.Require(r, "the imported animals' owner exists", len(owners) == 1, "1 owner", show(len(owners)))
			items, last := listAll(t, ownerPath(owners[0]["id"])+"/animals", nil)
			species := []any{}
			for _, it := range items {
				species = append(species, it["species"])
			}
			t.Equal(last, "a bird, a cat and a dog, in line order", []any{"bird", "cat", "dog"}, species)
		}),
		oneTest("reservation-animal-id", "A reservation is booked with animal_id; dog_id is no longer a field", animalIDOne, func(t *suite.T) {
			room := createRoom(t, "large", "large")
			d := ready(t, "dog", nil)
			old := nights(0, 2).body(t, d["id"], obj{"cage_id": cage(room, 1)["id"]})
			delete(old, "animal_id")
			old["dog_id"] = d["id"]
			t.Error(t.Do("POST", "/reservations", old), 400, "validation_failed")
			res := reserveIn(t, d["id"], cage(room, 1), nights(0, 2))
			t.Equal(nil, "the reservation's animal_id", d["id"], res["animal_id"])
			_, stale := res["dog_id"]
			t.True(nil, "the reservation has no dog_id field", !stale, "no dog_id", "dog_id: "+show(res["dog_id"]))
		}),
		oneTest("heat-bird", "A heat period for a bird is 409 not_applicable", "A heat period for a cat or a bird is `409 not_applicable`, as it is for a male dog.", func(t *suite.T) {
			b := createAnimal(t, "bird", obj{"sex": "female"})
			s := nights(0, 3)
			t.Error(t.Do("POST", animalPath(t, b["id"])+"/heat-periods", obj{"start_date": date(s.start), "end_date": date(s.end)}), 409, "not_applicable")
		}),
	)

	suite.AddMigration(suite.Migration{
		To: one, ID: "upgrade/5.0.0/one-register",
		Title: "A dog, a cat and a bird from 4.1.0 are animals with their ids, species and fields; their reservations, vaccinations and cages name them as animal_id; old audit entries keep their entity",
		Rule:  upRule5,
		Before: func(t *suite.T) map[string]string {
			o := createOwner(t, "Before The Merge", phone())
			c := of(t, "cat", o["id"], obj{"sex": "female", "neutered": true, "weight_kg": 4})
			d := of(t, "dog", o["id"], obj{"weight_kg": 30})
			b := of(t, "bird", o["id"], obj{"flightless": true})
			for _, a := range []obj{c, d, b} {
				vaccinate(t, a)
			}
			room := createRoom(t, "large", "large//closed")
			s := nights(0, 2)
			res := reserveIn(t, d["id"], cage(room, 1), s)
			resBird := reserveIn(t, b["id"], cage(room, 2), s)
			return map[string]string{
				"owner": fmt.Sprint(o["id"]), "cat": fmt.Sprint(c["id"]), "dog": fmt.Sprint(d["id"]), "bird": fmt.Sprint(b["id"]),
				"room": fmt.Sprint(room["id"]), "night": date(s.start), "res": fmt.Sprint(res["id"]), "res_bird": fmt.Sprint(resBird["id"]),
			}
		},
		After: func(t *suite.T, s map[string]string) {
			for _, sp := range []string{"cat", "dog", "bird"} {
				know(s[sp], sp)
				r, a := getAnimal(t, s[sp])
				t.Equal(r, "the "+sp+" from 4.1.0 is an animal with its species", sp, a["species"])
			}
			r, c := getAnimal(t, s["cat"])
			t.Equal(r, "the cat is still neutered", true, c["neutered"])
			r, b := getAnimal(t, s["bird"])
			t.Equal(r, "the bird is still flightless", true, b["flightless"])
			t.Equal(r, "the bird is still vaccinated", true, b["vaccinated"])
			items, last := listAll(t, ownerPath(s["owner"])+"/animals", url.Values{"limit": {"1"}})
			t.Equal(last, "the owner's animals in the order they were registered", []string{s["cat"], s["dog"], s["bird"]}, ids(items))
			for key, sp := range map[string]string{"res": "dog", "res_bird": "bird"} {
				r2 := t.Do("GET", reservationPath(s[key]), nil)
				t.Status(r2, 200)
				t.Equal(r2, "the "+sp+"'s reservation has it as animal_id", s[sp], r2.Obj(t)["animal_id"])
			}
			r3 := t.Do("GET", roomPath(s["room"])+"?date="+s["night"], nil)
			t.Status(r3, 200)
			t.Equal(r3, "cage 2 holds the bird as animal_id", s["bird"], cage(r3.Obj(t), 2)["animal_id"])
			r4 := t.Do("GET", animalPath(t, s["bird"])+"/vaccinations", nil)
			t.Status(r4, 200)
			if vs := r4.Arr(t); len(vs) > 0 {
				t.Equal(r4, "the bird's vaccination has it as animal_id", s["bird"], field(vs[0], "animal_id"))
			} else {
				t.True(r4, "the bird keeps its vaccination", false, "1 vaccination", "none")
			}
			es, lastAudit := audit(t, "cat", s["cat"])
			t.Equal(lastAudit, "the cat's entry from before 5.0.0 keeps entity cat", []any{"create"}, actions(es))
			t.Status(putAnimal(t, s["cat"], animalInput("cat", obj{"name": "After The Merge", "sex": "female", "neutered": true, "owner": nil, "owner_id": s["owner"]})), 200)
			es, lastAudit = audit(t, "animal", s["cat"])
			t.Equal(lastAudit, "a change made in 5.0.0 has entity animal", []any{"update"}, actions(es))
		},
	})
}
