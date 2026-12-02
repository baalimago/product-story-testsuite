// Package animals holds the hidden tests for 2.x and 3.x of the Kennel API
// (animals, cats, problem+json). Tests about the register, vaccinations and
// rooms keep running in 3.x; tests about check-in stop at 3.0.0, where
// reservations replace it.
package animals

import (
	"fmt"
	"net/url"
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
		"name":     uniq(map[string]string{"dog": "Rex", "cat": "Tom"}[species]),
		"breed":    map[string]string{"dog": "Beagle", "cat": "Siamese"}[species],
		"sex":      "male",
		"neutered": true,
		"owner":    obj{"name": "Ada Lovelace", "phone": "+358 40 1234567"},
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

func createAnimal(t *suite.T, species string, overrides obj) obj {
	r := t.Do("POST", "/animals", animalInput(species, overrides))
	t.Status(r, 201)
	a := r.Obj(t)
	if _, ok := a["id"].(string); !ok {
		t.Fatalf(r, "created animal has a string `id`", "a string id", show(a["id"]))
	}
	return a
}

func animalPath(id any) string { return "/animals/" + url.PathEscape(fmt.Sprint(id)) }

func getAnimal(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", animalPath(id), nil)
	t.Status(r, 200)
	return r, r.Obj(t)
}

// vaccines are the types each species needs.
var vaccines = map[string][]string{
	"dog": {"rabies", "dhpp", "bordetella"},
	"cat": {"rabies", "fvrcp"},
}

func addVaccination(t *suite.T, id any, typ string, administered, expires time.Time) obj {
	r := t.Do("POST", animalPath(id)+"/vaccinations", obj{
		"type": typ, "administered_on": date(administered), "expires_on": date(expires),
	})
	t.Status(r, 201)
	return r.Obj(t)
}

// vaccinate gives an animal every vaccine its species needs, from long ago
// until far ahead, so it is valid today and for any stay the tests book.
func vaccinate(t *suite.T, a obj) {
	for _, typ := range vaccines[a["species"].(string)] {
		addVaccination(t, a["id"], typ, time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), vaccinatedUntil)
	}
}

// ready registers an animal that passes the vaccination rule.
func ready(t *suite.T, species string, overrides obj) obj {
	a := createAnimal(t, species, overrides)
	vaccinate(t, a)
	return a
}

// createRoom makes a room. Each cage is a size, or "size/species".
func createRoom(t *suite.T, cages ...string) obj {
	list := make([]any, 0, len(cages))
	for _, c := range cages {
		size, species := c, ""
		for i := range c {
			if c[i] == '/' {
				size, species = c[:i], c[i+1:]
			}
		}
		m := obj{"size": size}
		if species != "" {
			m["species"] = species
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
	r := t.Do("POST", animalPath(id)+"/check-in", b)
	t.Status(r, 201)
	return r.Obj(t)
}

func placeIn(t *suite.T, id any, c obj) obj { return checkIn(t, id, obj{"cage_id": c["id"]}) }

func checkOut(t *suite.T, id any) obj {
	r := t.Do("POST", animalPath(id)+"/check-out", nil)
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
				r, a := getAnimal(t, rec.ID)
				t.Equal(r, "an animal written earlier keeps its name", rec.Name, a["name"])
				t.Equal(r, "an animal written earlier keeps its species", rec.Species, a["species"])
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
