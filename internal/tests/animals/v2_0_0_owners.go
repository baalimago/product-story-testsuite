package animals

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// Owners and import came in 1.5.0 for dogs; 2.0.0 carries them over to
// animals. The 1.5.0 API itself keeps running under /v1 (its tests run
// there); the tests here check that both APIs share one set of data.

const (
	ownerRule  = "Owner: give either `owner_id` (an existing owner) or `owner` (name and phone), not both and not neither (`400 validation_failed`). An unknown `owner_id` is `422 unknown_owner`. An inline `owner` is matched to the existing owner with the same phone number, and that owner is used as it is."
	importRule = "An import takes newline-delimited JSON, one input per line. Each line is imported or rejected on its own, by the same rules as registering one animal; `errors` has one entry per rejected line with its `line` (from 1, counting blank lines) and `code`."
	v1Rule     = "Until 3.0.0 the Kennel API 1.5.0 stays served, unchanged, under `/v1`, on the same data as this API, but only knows dogs. Cats don't exist in `/v1`. A cage holding a cat shows `dog_id: null` there but is not free (placing a dog in it is `409 cage_occupied`). Asking for a cage the dog may not use is `400 invalid_placement`, and automatic placement skips such cages."
	ndjson     = "application/x-ndjson"
)

func phone() string {
	return fmt.Sprintf("+44 20 %06d %04d", time.Now().UnixNano()%1_000_000, seq.Add(1)%10_000)
}

// reformat writes the same digits differently.
func reformat(p string) string {
	var d strings.Builder
	for _, r := range p {
		if r >= '0' && r <= '9' {
			d.WriteRune(r)
		}
	}
	s := d.String()
	return "(" + s[:2] + ") " + s[2:5] + "-" + s[5:]
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func createOwner(t *suite.T, name, ph string) obj {
	r := t.Do("POST", "/owners", ownerWire(t, obj{"name": name, "phone": ph}))
	t.Status(r, 201)
	o := r.Obj(t)
	if _, ok := o["id"].(string); !ok {
		t.Fatalf(r, "created owner has a string `id`", "a string id", show(o["id"]))
	}
	return o
}

func ownerPath(id any) string { return "/owners/" + url.PathEscape(fmt.Sprint(id)) }

// of registers an animal of the given species for the owner with this id.
func of(t *suite.T, species string, ownerID any, overrides obj) obj {
	o := obj{"owner": nil, "owner_id": ownerID}
	for k, v := range overrides {
		o[k] = v
	}
	return createAnimal(t, species, o)
}

// importPath is where animals of a species are imported.
func importPath(t *suite.T, species string) string { return animalsPath(t, species) + "/import" }

// line is one line of an import: an animalInput as it is sent.
func line(t *suite.T, in obj) string { return mustJSON(wire(t, in)) }

func importLines(t *suite.T, species string, lines ...string) (*suite.Resp, obj) {
	r := t.DoWith("POST", importPath(t, species), strings.Join(lines, "\n"), map[string]string{"Content-Type": ndjson})
	t.Status(r, 200)
	return r, r.Obj(t)
}

// ownerAnimalsPath lists an owner's animals of one species.
func ownerAnimalsPath(t *suite.T, owner any, species string) string {
	if unified(t) {
		return ownerPath(owner) + "/animals"
	}
	return ownerPath(owner) + "/" + species + "s"
}

// ownerAnimals lists an owner's animals: before 5.0.0 the dogs, then the
// cats, then the birds, each from its own listing.
func ownerAnimals(t *suite.T, owner any, query url.Values) ([]obj, *suite.Resp) {
	if unified(t) {
		return listAll(t, ownerAnimalsPath(t, owner, ""), query)
	}
	var out []obj
	var last *suite.Resp
	for _, sp := range allSpecies(t) {
		items, r := listAll(t, ownerAnimalsPath(t, owner, sp), query)
		for _, it := range items {
			know(it["id"], sp)
		}
		out, last = append(out, items...), r
	}
	return out, last
}

func init() {
	suite.Add(
		// ---- owners ----------------------------------------------------------
		suite.Test{
			ID: "v2/owners/animals", Since: "2.0.0",
			Title: "An owner's dogs and cats are listed under the owner, one page at a time",
			Rule:  "The owner's animals are listed under the owner, ordered by `created_at` ascending, one page at a time.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Grace Hopper", phone())
				d := of(t, "dog", o["id"], nil)
				older := of(t, "cat", o["id"], nil)
				c := of(t, "cat", o["id"], nil)
				items, last := ownerAnimals(t, o["id"], url.Values{"limit": {"1"}})
				want := []string{fmt.Sprint(d["id"]), fmt.Sprint(older["id"]), fmt.Sprint(c["id"])}
				t.Equal(last, "the owner's dog and two cats, oldest first", want, ids(items))
			},
		},
		suite.Test{
			ID: "v2/owners/animals-404", Since: "2.0.0",
			Title: "Listing the cats of an unknown owner is 404 not_found",
			Rule:  problemRule,
			Run: func(t *suite.T) {
				r := t.Do("GET", ownerAnimalsPath(t, "no-such-owner", "cat"), nil)
				t.Error(r, 404, "not_found")
			},
		},
		suite.Test{
			ID: "v2/owners/problem-json", Since: "2.0.0",
			Title: "Errors from /owners are application/problem+json too",
			Rule:  problemRule + " Owner phone numbers must contain at least one digit (`400 validation_failed`).",
			Run: func(t *suite.T) {
				r := t.Do("POST", "/owners", ownerWire(t, obj{"name": "No Digits", "phone": "call me"}))
				t.Error(r, 400, "validation_failed")
				t.True(r, "the error is application/problem+json", strings.HasPrefix(r.ContentType, "application/problem+json"),
					"application/problem+json", r.ContentType)
			},
		},
		suite.Test{
			ID: "v2/owners/phone-taken", Since: "2.0.0",
			Title: "Registering a phone number another owner has is 409 phone_taken, naming that owner in owner_id",
			Rule:  "A phone number another owner already has is `409 phone_taken`, with that owner's id in the problem's `owner_id`. Phone numbers are the same when their digits are.",
			Run: func(t *suite.T) {
				ph := phone()
				o := createOwner(t, "First", ph)
				r := t.Do("POST", "/owners", ownerWire(t, obj{"name": "Second", "phone": reformat(ph)}))
				t.Error(r, 409, "phone_taken")
				t.Equal(r, "the problem names the owner who has the number", o["id"], r.Obj(t)["owner_id"])
			},
		},
		suite.Test{
			ID: "v2/owners/delete-with-animals", Since: "2.0.0",
			Title: "An owner who still has a cat can't be removed: 409 owner_has_animals",
			Rule:  "An owner who still has animals can't be removed (`409 owner_has_animals`).",
			Run: func(t *suite.T) {
				o := createOwner(t, "Cat Person", phone())
				of(t, "cat", o["id"], nil)
				r := t.Do("DELETE", ownerPath(o["id"]), nil)
				t.Error(r, 409, "owner_has_animals")
			},
		},
		suite.Test{
			ID: "v2/owners/replace-shows-on-animals", Since: "2.0.0",
			Title: "Replacing an owner's details shows on their cats at once",
			Rule:  "`PUT /owners/{owner_id}`: every animal of the owner shows the new details at once.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Old Name", phone())
				c := of(t, "cat", o["id"], nil)
				ph := phone()
				r := t.Do("PUT", ownerPath(o["id"]), ownerWire(t, obj{"name": "New Name", "phone": ph}))
				t.Status(r, 200)
				r2, got := getAnimal(t, c["id"])
				t.Equal(r2, "the cat shows its owner's new details", ownerShown(t, "New Name", ph), ownerOf(t, got))
				t.Equal(r2, "the cat keeps its owner", o["id"], ownerID(t, got))
			},
		},

		// ---- owners on animals ----------------------------------------------
		suite.Test{
			ID: "v2/animals/owner-id", Since: "2.0.0",
			Title: "A cat registered with owner_id shows that owner's details and id",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				ph := phone()
				o := createOwner(t, "Ada", ph)
				c := of(t, "cat", o["id"], nil)
				r, got := getAnimal(t, c["id"])
				t.Equal(r, "the cat's owner", o["id"], ownerID(t, got))
				t.Equal(r, "the cat's owner details", ownerShown(t, "Ada", ph), ownerOf(t, got))
			},
		},
		suite.Test{
			ID: "v2/animals/inline-owner-matches-phone", Since: "2.0.0",
			Title: "A cat with an inline owner whose phone matches a dog's owner (other formatting) gets that owner",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				ph := phone()
				d := createAnimal(t, "dog", obj{"owner": obj{"name": "Dog Owner", "phone": ph}})
				c := createAnimal(t, "cat", obj{"owner": obj{"name": "Someone Else", "phone": reformat(ph)}})
				r, got := getAnimal(t, c["id"])
				t.Equal(r, "the cat has the dog's owner", ownerID(t, d), ownerID(t, got))
				t.Equal(r, "the existing owner's name is kept", "Dog Owner", fmt.Sprint(field(ownerOf(t, got), "name")))
			},
		},
		suite.Test{
			ID: "v2/animals/owner-both", Since: "2.0.0",
			Title: "Giving both owner and owner_id is 400 validation_failed",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				o := createOwner(t, "Both", phone())
				r := postAnimal(t, animalInput("cat", obj{"owner_id": o["id"]}))
				t.Error(r, 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v2/animals/owner-neither", Since: "2.0.0",
			Title: "Giving neither owner nor owner_id is 400 validation_failed",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				r := postAnimal(t, animalInput("dog", obj{"owner": nil}))
				t.Error(r, 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v2/animals/owner-unknown", Since: "2.0.0",
			Title: "An unknown owner_id is 422 unknown_owner",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				r := postAnimal(t, animalInput("cat", obj{"owner": nil, "owner_id": "no-such-owner"}))
				t.Error(r, 422, "unknown_owner")
			},
		},
		suite.Test{
			ID: "v2/animals/filter-owner", Since: "2.0.0",
			Title: "Listing dogs and cats with owner_id=... gives only that owner's animals",
			Rule:  "The `owner_id` filter on a listing of animals: only this owner's animals.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Filter", phone())
				d := of(t, "dog", o["id"], nil)
				c := of(t, "cat", o["id"], nil)
				createAnimal(t, "cat", obj{"owner": obj{"name": "Other", "phone": phone()}})
				items, last := listEvery(t, url.Values{"owner_id": {fmt.Sprint(o["id"])}})
				t.Equal(last, "only the owner's animals", []string{fmt.Sprint(d["id"]), fmt.Sprint(c["id"])}, ids(items))
			},
		},
		suite.Test{
			ID: "v2/animals/change-owner", Since: "2.0.0",
			Title: "Moving a cat to another owner with PUT leaves the old owner in place",
			Rule:  "Changing an animal's owner leaves the previous owner in place, even with no animals left.",
			Run: func(t *suite.T) {
				a := createOwner(t, "From", phone())
				b := createOwner(t, "To", phone())
				c := of(t, "cat", a["id"], nil)
				in := animalInput("cat", obj{"name": c["name"], "owner": nil, "owner_id": b["id"]})
				r := putAnimal(t, c["id"], in)
				t.Status(r, 200)
				t.Equal(r, "the cat has its new owner", b["id"], ownerID(t, r.Obj(t)))
				r2 := t.Do("GET", ownerPath(a["id"]), nil)
				t.Status(r2, 200)
			},
		},

		// ---- import -----------------------------------------------------------
		suite.Test{
			ID: "v2/import/lines", Since: "2.0.0",
			Title: "An import of cats imports the good lines and rejects a bad one by its line number",
			Rule:  importRule,
			Run: func(t *suite.T) {
				ph := phone()
				own := obj{"name": "Importer", "phone": ph}
				first := animalInput("cat", obj{"owner": own})
				second := animalInput("cat", obj{"owner": own})
				r, res := importLines(t, "cat",
					line(t, first),
					"",
					line(t, animalInput("cat", obj{"owner": own, "name": ""})),
					line(t, second),
				)
				t.Equal(r, "two lines imported", 2, res["imported"])
				t.Equal(r, "one line rejected", 1, res["rejected"])
				errs, _ := res["errors"].([]any)
				t.Require(r, "one error entry", len(errs) == 1, "1", show(len(errs)))
				e, _ := errs[0].(obj)
				t.Equal(r, "the bad line is line 3, counting the blank line", 3, e["line"])
				t.Equal(r, "the bad line has the code registering it alone would give", "validation_failed", e["code"])
				owners, _ := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Require(r, "the imported animals' owner exists", len(owners) == 1, "1 owner", show(len(owners)))
				items, last := listAll(t, ownerAnimalsPath(t, owners[0]["id"], "cat"), nil)
				names := []any{}
				for _, it := range items {
					names = append(names, it["name"])
				}
				t.Equal(last, "the two cats, in line order", []any{first["name"], second["name"]}, names)
			},
		},
		suite.Test{
			ID: "v2/import/keeps-going", Since: "2.0.0",
			Title: "An import of dogs rejects a line without sex and keeps going",
			Rule:  importRule,
			Run: func(t *suite.T) {
				own := obj{"name": "Importer", "phone": phone()}
				r, res := importLines(t, "dog",
					line(t, animalInput("dog", obj{"owner": own, "sex": nil})),
					line(t, animalInput("dog", obj{"owner": own})),
				)
				t.Equal(r, "one line imported", 1, res["imported"])
				t.Equal(r, "one line rejected", 1, res["rejected"])
			},
		},
		suite.Test{
			ID: "v2/import/too-many-lines", Since: "2.0.0",
			Title: "An import of more than 10,000 lines is 400 too_many_lines and imports nothing",
			Rule:  "At most 10,000 lines. Blank lines are skipped and not counted. More lines are rejected as a whole with `400 too_many_lines` and nothing is imported.",
			Run: func(t *suite.T) {
				ph := phone()
				one := line(t, animalInput("cat", obj{"owner": obj{"name": "Bulk", "phone": ph}}))
				lines := make([]string, 10_001)
				for i := range lines {
					lines[i] = one
				}
				r := t.DoWith("POST", importPath(t, "cat"), strings.Join(lines, "\n"), map[string]string{"Content-Type": ndjson})
				t.Error(r, 400, "too_many_lines")
				owners, last := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Equal(last, "nothing was imported, not even the owner", 0, len(owners))
			},
		},

		// ---- /v1 on the same data --------------------------------------------
		suite.Test{
			ID: "v2/v1/dog-shared", Since: "2.0.0", Until: "3.0.0",
			Title: "A dog registered through /v1/dogs is the same dog in /dogs, and changes show both ways",
			Rule:  v1Rule,
			Run: func(t *suite.T) {
				ph := phone()
				r := t.Do("POST", "/v1/dogs", obj{"name": uniq("Old"), "breed": "Beagle", "sex": "male", "neutered": true,
					"owner": obj{"name": "V1 Owner", "phone": ph}})
				t.Status(r, 201)
				d := r.Obj(t)
				know(d["id"], "dog")
				r2, a := getAnimal(t, d["id"])
				t.Equal(r2, "the /v1 dog keeps its name", d["name"], a["name"])
				t.Equal(r2, "the /v1 dog keeps its owner", d["owner_id"], a["owner_id"])
				in := animalInput("dog", obj{"name": "Renamed", "owner": nil, "owner_id": a["owner_id"]})
				t.Status(putAnimal(t, d["id"], in), 200)
				r3 := t.Do("GET", "/v1/dogs/"+url.PathEscape(fmt.Sprint(d["id"])), nil)
				t.Status(r3, 200)
				t.Equal(r3, "/v1 sees the change made through /dogs", "Renamed", r3.Obj(t)["name"])
			},
		},
		suite.Test{
			ID: "v2/v1/cat-invisible", Since: "2.0.0", Until: "3.0.0",
			Title: "Cats don't exist in /v1: GET /v1/dogs/{cat} is 404 and an owner's /v1 dog list leaves cats out",
			Rule:  v1Rule,
			Run: func(t *suite.T) {
				o := createOwner(t, "Mixed", phone())
				d := of(t, "dog", o["id"], nil)
				c := of(t, "cat", o["id"], nil)
				r := t.Do("GET", "/v1/dogs/"+url.PathEscape(fmt.Sprint(c["id"])), nil)
				t.Status(r, 404)
				r2 := t.Do("GET", "/v1/owners/"+url.PathEscape(fmt.Sprint(o["id"]))+"/dogs", nil)
				t.Status(r2, 200)
				items, _ := r2.Obj(t)["items"].([]any)
				got := []string{}
				for _, it := range items {
					if m, ok := it.(obj); ok {
						got = append(got, fmt.Sprint(m["id"]))
					}
				}
				t.Equal(r2, "the owner's /v1 dogs are the dog only", []string{fmt.Sprint(d["id"])}, got)
				r3 := t.Do("DELETE", "/v1/owners/"+url.PathEscape(fmt.Sprint(o["id"])), nil)
				t.Status(r3, 409)
			},
		},
		suite.Test{
			ID: "v2/v1/cage-with-cat", Since: "2.0.0", Until: visits,
			Title: "In /v1 a cage holding a cat shows dog_id null but is not free",
			Rule:  v1Rule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				c := ready(t, "cat", nil)
				placeIn(t, c["id"], cage(room, 1))
				rp := "/v1/rooms/" + url.PathEscape(fmt.Sprint(room["id"]))
				r := t.Do("GET", rp, nil)
				t.Status(r, 200)
				cages, _ := r.Obj(t)["cages"].([]any)
				t.Require(r, "the room has its one cage", len(cages) == 1, "1 cage", show(len(cages)))
				t.Equal(r, "the cat's cage shows dog_id null in /v1", nil, cages[0].(obj)["dog_id"])
				d := ready(t, "dog", nil)
				dp := "/v1/dogs/" + url.PathEscape(fmt.Sprint(d["id"]))
				r2 := t.Do("POST", dp+"/check-in", obj{"cage_id": cage(room, 1)["id"]})
				t.Status(r2, 409)
				t.Equal(r2, "the cat's cage is occupied", "cage_occupied", r2.Obj(t)["error"])
				r3 := t.Do("POST", dp+"/check-in", obj{"room_id": room["id"]})
				t.Status(r3, 409)
				t.Equal(r3, "the room holding only the cat is full", "room_full", r3.Obj(t)["error"])
			},
		},
		suite.Test{
			ID: "v2/v1/cat-only-cage", Since: "2.0.0", Until: visits,
			Title: "In /v1 a dog can't be placed in a cage for cats only: 400 invalid_placement, and room_id skips it",
			Rule:  v1Rule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large/cat")
				d := ready(t, "dog", nil)
				dp := "/v1/dogs/" + url.PathEscape(fmt.Sprint(d["id"]))
				r := t.Do("POST", dp+"/check-in", obj{"cage_id": cage(room, 1)["id"]})
				t.Status(r, 400)
				t.Equal(r, "the closest 1.x code for a cage the dog may not use", "invalid_placement", r.Obj(t)["error"])
				r2 := t.Do("POST", dp+"/check-in", obj{"room_id": room["id"]})
				t.Status(r2, 409)
				t.Equal(r2, "a room with only a cat cage is full for a dog", "room_full", r2.Obj(t)["error"])
			},
		},
		suite.Test{
			ID: "v2/v1/check-in-shared", Since: "2.0.0", Until: visits,
			Title: "A dog checked in through /v1 is checked in for /dogs too",
			Rule:  v1Rule,
			Run: func(t *suite.T) {
				room := createRoom(t, "large")
				d := ready(t, "dog", nil)
				dp := "/v1/dogs/" + url.PathEscape(fmt.Sprint(d["id"]))
				r := t.Do("POST", dp+"/check-in", obj{"cage_id": cage(room, 1)["id"]})
				t.Status(r, 201)
				r2 := t.Do("POST", animalPath(t, d["id"])+"/check-in", nil)
				t.Error(r2, 409, "already_checked_in")
				r3, got := getRoom(t, room["id"])
				t.Equal(r3, "the room view shows the dog in its cage", d["id"], ref(t, cage(got, 1)))
				checkOut(t, d["id"])
			},
		},
	)
}
