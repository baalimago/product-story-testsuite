// Package animals holds the hidden tests for 2.x and 3.x of the Kennel API
// (animals, cats, problem+json). Tests about the register, vaccinations and
// rooms keep running in 3.x; tests about check-in stop at 3.0.0, where
// reservations replace it.
package animals

import (
	"fmt"
	"math"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

type obj = map[string]any

const (
	// visits marks tests that use check-in, check-out or move, which 3.0.0
	// removes.
	visits = "3.0.0"
)

// seq numbers names and stays numbers booked nights. Both start again with
// every run (suite.Reset).
var seq, stays atomic.Int64

func init() {
	suite.OnReset(func() {
		seq.Store(0)
		stays.Store(0)
	})
}

// vaccinatedUntil is when the vaccinations the helpers give run out: after
// any night a test can book (see nights).
var vaccinatedUntil = time.Date(2999, 12, 31, 0, 0, 0, 0, time.UTC)

func uniq(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano()%1_000_000, seq.Add(1))
}

func today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

func date(t time.Time) string { return t.Format("2006-01-02") }

func show(v any) string { return suite.Show(v) }

// animalInput is a valid body for species ("dog" or "cat"). Overrides
// replace or add fields; a nil value removes the field.
func animalInput(species string, overrides obj) obj {
	in := obj{
		"species":  species,
		"name":     uniq(map[string]string{"dog": "Rex", "cat": "Tom", "bird": "Polly"}[species]),
		"breed":    map[string]string{"dog": "Beagle", "cat": "Siamese", "bird": "Cockatiel"}[species],
		"sex":      "male",
		"neutered": true,
		"owner":    obj{"name": "Ada Lovelace", "phone": "+358 40 1234567"},
	}
	if species == "bird" {
		delete(in, "neutered")
		in["flightless"] = false
	}
	for k, v := range overrides {
		if v == nil {
			delete(in, k)
		} else {
			in[k] = v
		}
	}
	return in
}

// kinds is the species of every animal the tests have seen, by id. Before
// 5.0.0 each species has its own resource, and the id alone doesn't say
// which.
var kinds sync.Map

func know(id any, species string) { kinds.Store(fmt.Sprint(id), species) }

func kindOf(id any) string {
	if v, ok := kinds.Load(fmt.Sprint(id)); ok {
		return v.(string)
	}
	return "dog"
}

// unified reports whether all species share /animals (from 5.0.0). Before
// that dogs are at /dogs, cats at /cats and birds at /birds.
func unified(t *suite.T) bool { return t.Version().AtLeast("5.0.0") }

// allSpecies are the species the version knows.
func allSpecies(t *suite.T) []string {
	if t.Version().AtLeast("4.0.0") {
		return []string{"dog", "cat", "bird"}
	}
	return []string{"dog", "cat"}
}

// animalsPath is where animals of a species are registered and listed.
func animalsPath(t *suite.T, species string) string {
	if unified(t) {
		return "/animals"
	}
	return "/" + species + "s"
}

func animalPath(t *suite.T, id any) string {
	return animalsPath(t, kindOf(id)) + "/" + url.PathEscape(fmt.Sprint(id))
}

// refKey is the field by which other objects refer to this animal:
// animal_id from 5.0.0, before that dog_id, cat_id or bird_id.
func refKey(t *suite.T, id any) string {
	if unified(t) {
		return "animal_id"
	}
	return kindOf(id) + "_id"
}

// ref is the animal an object (a cage, a visit, a reservation) refers to,
// or nil. Before 5.0.0 it also reports when more than one species' id is
// set.
func ref(t *suite.T, m obj) any {
	if unified(t) {
		return m["animal_id"]
	}
	var got any
	for _, s := range allSpecies(t) {
		if v := m[s+"_id"]; v != nil {
			if got != nil {
				return "more than one of dog_id, cat_id, bird_id is set"
			}
			got = v
		}
	}
	return got
}

// entity is the audit log's name for an animal's kind.
func entity(t *suite.T, id any) string {
	if unified(t) {
		return "animal"
	}
	return kindOf(id)
}

// grams reports whether cats (and birds) are weighed in grams (from 2.1.0).
func grams(t *suite.T) bool { return t.Version().AtLeast("2.1.0") }

// phoneList reports whether an owner has `phones` (from 2.3.0), not `phone`.
func phoneList(t *suite.T) bool { return t.Version().AtLeast("2.3.0") }

// custody reports whether an animal has `owner_ids` and `owners` (from
// 3.3.0), not `owner_id` and `owner`.
func custody(t *suite.T) bool { return t.Version().AtLeast("3.3.0") }

// wire is an animal input as sent. The tests write inputs in their oldest
// shape and wire turns them into the version's: `species` is a field only
// from 5.0.0; from 2.1.0 a cat's or bird's `weight_kg` is `weight_g`; from
// 2.3.0 an inline owner's `phone` is `phones`; from 3.3.0 `owner_id` is
// `owner_ids`.
func wire(t *suite.T, in obj) obj {
	out := obj{}
	for k, v := range in {
		out[k] = v
	}
	if !unified(t) {
		delete(out, "species")
	}
	if kg, ok := out["weight_kg"]; ok && grams(t) && speciesOf(in) != "dog" {
		delete(out, "weight_kg")
		switch n := kg.(type) {
		case int:
			out["weight_g"] = n * 1000
		case float64:
			out["weight_g"] = int(math.Round(n * 1000))
		default:
			out["weight_g"] = kg
		}
	}
	if o, ok := out["owner"].(obj); ok && phoneList(t) {
		out["owner"] = ownerWire(t, o)
	}
	if id, ok := out["owner_id"]; ok && custody(t) {
		delete(out, "owner_id")
		out["owner_ids"] = []any{id}
	}
	return out
}

// ownerWire is an owner body as sent: from 2.3.0 `phone` is `phones`.
func ownerWire(t *suite.T, o obj) obj {
	out := obj{}
	for k, v := range o {
		out[k] = v
	}
	if ph, ok := out["phone"]; ok && phoneList(t) {
		delete(out, "phone")
		out["phones"] = []any{ph}
	}
	return out
}

// ownerShown is how an owner with one phone number shows on an animal.
func ownerShown(t *suite.T, name, ph string) obj {
	return ownerWire(t, obj{"name": name, "phone": ph})
}

// ownerID is the animal's owner: from 3.3.0 the first of its owner_ids.
func ownerID(t *suite.T, a obj) any {
	if !custody(t) {
		return a["owner_id"]
	}
	list, _ := a["owner_ids"].([]any)
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// ownerOf is the owner shown on an animal: from 3.3.0 the first of its
// owners.
func ownerOf(t *suite.T, a obj) any {
	if !custody(t) {
		return a["owner"]
	}
	list, _ := a["owners"].([]any)
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// phonesOf is an owner's numbers: from 2.3.0 `phones`, before the one
// `phone`.
func phonesOf(t *suite.T, o obj) []any {
	if !phoneList(t) {
		return []any{o["phone"]}
	}
	list, _ := o["phones"].([]any)
	return list
}

func speciesOf(in obj) string {
	if s, ok := in["species"].(string); ok && (s == "cat" || s == "bird") {
		return s
	}
	return "dog"
}

// postAnimal registers an animal from an animalInput.
func postAnimal(t *suite.T, in obj) *suite.Resp { return postAnimalWith(t, in, nil) }

func postAnimalWith(t *suite.T, in obj, headers map[string]string) *suite.Resp {
	r := t.DoWith("POST", animalsPath(t, speciesOf(in)), wire(t, in), headers)
	if r.Status == 201 {
		if m, ok := r.JSON.(obj); ok && m["id"] != nil {
			know(m["id"], speciesOf(in))
		}
	}
	return r
}

// putAnimal replaces an animal with an animalInput.
func putAnimal(t *suite.T, id any, in obj) *suite.Resp {
	return t.Do("PUT", animalPath(t, id), wire(t, in))
}

// tag adds the species to an animal as the tests see it, where the API
// itself doesn't carry one.
func tag(t *suite.T, a obj, species string) obj {
	if a != nil && !unified(t) {
		a["species"] = species
	}
	return a
}

func createAnimal(t *suite.T, species string, overrides obj) obj {
	r := postAnimal(t, animalInput(species, overrides))
	t.Status(r, 201)
	a := r.Obj(t)
	if _, ok := a["id"].(string); !ok {
		t.Fatalf(r, "created animal has a string `id`", "a string id", show(a["id"]))
	}
	return tag(t, a, species)
}

func getAnimal(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", animalPath(t, id), nil)
	t.Status(r, 200)
	return r, tag(t, r.Obj(t), kindOf(id))
}

// listAnimals lists one species.
func listAnimals(t *suite.T, species string, query url.Values) ([]obj, *suite.Resp) {
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	if unified(t) {
		q.Set("species", species)
	}
	items, last := listAll(t, animalsPath(t, species), q)
	for _, it := range items {
		know(it["id"], species)
		tag(t, it, species)
	}
	return items, last
}

// listEvery lists the animals of every species: before 5.0.0, where each
// has a listing of its own, dogs first, then cats, then birds.
func listEvery(t *suite.T, query url.Values) ([]obj, *suite.Resp) {
	if unified(t) {
		return listAll(t, "/animals", query)
	}
	var out []obj
	var last *suite.Resp
	for _, s := range allSpecies(t) {
		items, r := listAnimals(t, s, query)
		out, last = append(out, items...), r
	}
	return out, last
}

// vaccines are the types each species needs.
var vaccines = map[string][]string{
	"dog":  {"rabies", "dhpp", "bordetella"},
	"cat":  {"rabies", "fvrcp"},
	"bird": {"polyomavirus"},
}

func addVaccination(t *suite.T, id any, typ string, administered, expires time.Time) obj {
	r := t.Do("POST", animalPath(t, id)+"/vaccinations", obj{
		"type": typ, "administered_on": date(administered), "expires_on": date(expires),
	})
	t.Status(r, 201)
	return r.Obj(t)
}

// vaccinate gives an animal every vaccine its species needs, from long ago
// until far ahead, so it is valid today and for any stay the tests book.
func vaccinate(t *suite.T, a obj) {
	for _, typ := range vaccines[kindOf(a["id"])] {
		addVaccination(t, a["id"], typ, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), vaccinatedUntil)
	}
}

// ready registers an animal that passes the vaccination rule.
func ready(t *suite.T, species string, overrides obj) obj {
	a := createAnimal(t, species, overrides)
	vaccinate(t, a)
	return a
}

// createRoom makes a room. Each cage is "size", "size/species" or
// "size/species/closed" (species may be empty).
func createRoom(t *suite.T, cages ...string) obj {
	list := make([]any, 0, len(cages))
	for _, c := range cages {
		parts := strings.Split(c, "/")
		m := obj{"size": parts[0]}
		if len(parts) > 1 && parts[1] != "" {
			m["species"] = parts[1]
		}
		if len(parts) > 2 {
			m["closed"] = true
		}
		list = append(list, m)
	}
	r := t.Do("POST", "/rooms", roomBody(t, list))
	t.Status(r, 201)
	return r.Obj(t)
}

// roomBody is a room with these cages; from 3.2.0 at location MAIN.
func roomBody(t *suite.T, cages []any) obj {
	b := obj{"name": uniq("Room"), "cages": cages}
	if t.Version().AtLeast("3.2.0") {
		b["location_id"] = mainLocation(t)
	}
	return b
}

// mainLocation is the id of location MAIN (3.2.0 on).
func mainLocation(t *suite.T) any {
	r := t.Do("GET", "/locations?code=MAIN", nil)
	t.Status(r, 200)
	list := r.Arr(t)
	t.Require(r, "there is a location with code MAIN", len(list) == 1, "1 location", show(len(list)))
	return field(list[0], "id")
}

func roomPath(id any) string { return "/rooms/" + url.PathEscape(fmt.Sprint(id)) }

func cage(room obj, number int) obj {
	cages, _ := room["cages"].([]any)
	for _, c := range cages {
		if m, ok := c.(obj); ok {
			if n, _ := m["number"].(float64); int(n) == number {
				return m
			}
		}
	}
	return obj{}
}

func getRoom(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", roomPath(id), nil)
	t.Status(r, 200)
	return r, r.Obj(t)
}

// checkIn checks an animal in (2.x). Without a room or cage in body, a
// fresh room with free cages is made first, since other tests fill cages.
func checkIn(t *suite.T, id any, body obj) obj {
	if body == nil || (body["room_id"] == nil && body["cage_id"] == nil) {
		createRoom(t, "large", "large")
	}
	var b any
	if body != nil {
		b = body
	}
	r := t.Do("POST", animalPath(t, id)+"/check-in", b)
	t.Status(r, 201)
	return r.Obj(t)
}

func placeIn(t *suite.T, id any, c obj) obj { return checkIn(t, id, obj{"cage_id": c["id"]}) }

func checkOut(t *suite.T, id any) obj {
	r := t.Do("POST", animalPath(t, id)+"/check-out", nil)
	t.Status(r, 200)
	return r.Obj(t)
}

// listAll follows next_cursor and returns every item.
func listAll(t *suite.T, path string, query url.Values) ([]obj, *suite.Resp) {
	if query == nil {
		query = url.Values{}
	}
	var out []obj
	var last *suite.Resp
	for page := 0; page < 10_000; page++ {
		p := path
		if len(query) > 0 {
			p += "?" + query.Encode()
		}
		r := t.Do("GET", p, nil)
		t.Status(r, 200)
		last = r
		body := r.Obj(t)
		items, _ := body["items"].([]any)
		for _, it := range items {
			if m, ok := it.(obj); ok {
				out = append(out, m)
			}
		}
		cursor, ok := body["next_cursor"].(string)
		if !ok || cursor == "" {
			return out, last
		}
		next := url.Values{}
		for k, vs := range query {
			next[k] = append([]string{}, vs...)
		}
		next.Set("cursor", cursor)
		if next.Get("limit") == "" {
			next.Set("limit", "100")
		}
		query = next
	}
	t.Fatalf(last, "pagination ends", "next_cursor eventually null", "more than 10000 pages")
	return nil, nil
}

func ids(items []obj) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprint(it["id"]))
	}
	return out
}

func has(items []obj, id any) bool {
	for _, it := range items {
		if fmt.Sprint(it["id"]) == fmt.Sprint(id) {
			return true
		}
	}
	return false
}

func init() {
	suite.AddCanary(suite.Canary{
		Since: "2.0.0",
		Write: func(t *suite.T) []suite.Record {
			var out []suite.Record
			for _, sp := range []string{"dog", "cat", "dog"} {
				a := createAnimal(t, sp, obj{"name": uniq("Keeper")})
				out = append(out, suite.Record{ID: fmt.Sprint(a["id"]), Name: fmt.Sprint(a["name"]), Species: sp})
			}
			return out
		},
		Check: func(t *suite.T, rs []suite.Record) {
			for _, rec := range rs {
				know(rec.ID, rec.Species)
				r, a := getAnimal(t, rec.ID)
				t.Equal(r, "an animal written earlier keeps its name", rec.Name, a["name"])
				if unified(t) {
					t.Equal(r, "an animal written earlier keeps its species", rec.Species, a["species"])
				}
			}
		},
	})
}

// placement is where a reservation puts its animal: from 4.0.0 its first
// segment, before that the reservation itself (room_id, cage_id).
func placement(t *suite.T, res any) obj {
	m, _ := res.(obj)
	if !t.Version().AtLeast("4.0.0") {
		return m
	}
	segs, _ := m["segments"].([]any)
	if len(segs) == 0 {
		return obj{}
	}
	s, _ := segs[0].(obj)
	return s
}

func resCage(t *suite.T, res any) any { return placement(t, res)["cage_id"] }
func resRoom(t *suite.T, res any) any { return placement(t, res)["room_id"] }
