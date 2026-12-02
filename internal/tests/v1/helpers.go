// Package v1 holds the hidden tests for the 1.x line of the Kennel API.
package v1

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

type obj = map[string]any

// v1Mount is where 2.x keeps serving the 1.5.0 API.
var v1Mount = &suite.Mount{From: "2.0.0", Prefix: "/v1", As: "1.5.0"}

// add registers 1.x tests. A test that still holds at 1.5.0 keeps running
// in 2.x against the 1.5.0 API under /v1, until that goes in 3.0.0.
func add(tests ...suite.Test) {
	for i := range tests {
		if tests[i].Until == "" {
			tests[i].Until = "3.0.0"
			tests[i].Mount = v1Mount
		}
	}
	suite.Add(tests...)
}

var seq atomic.Int64

func init() { suite.OnReset(func() { seq.Store(0) }) }

// created checks the Location header of a 201: the new resource's path.
// Under /v1 the header may carry the mount's prefix or leave it out; the
// spec doesn't say which.
func created(t *suite.T, r *suite.Resp, what, path string) {
	got := r.Header.Get("Location")
	if p := t.Prefix(); p != "" && got == p+path {
		return
	}
	t.Equal(r, what, path, got)
}

// uniq makes names unique per run so tests can find their own data even
// though the service keeps state across tests.
func uniq(prefix string) string {
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano()%1_000_000, seq.Add(1))
}

func today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

func date(t time.Time) string { return t.Format("2006-01-02") }

// dogInput is a valid request body; overrides replace or add fields, and a
// nil override value removes the field.
func dogInput(overrides obj) obj {
	in := obj{
		"name":     uniq("Rex"),
		"breed":    "Beagle",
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

// createDog registers a dog and returns the response body.
func createDog(t *suite.T, overrides obj) obj {
	r := t.Do("POST", "/dogs", dogInput(overrides))
	t.Status(r, 201)
	d := r.Obj(t)
	if _, ok := d["id"].(string); !ok {
		t.Fatalf(r, "created dog has a string `id`", "a string id", fmt.Sprint(d["id"]))
	}
	return d
}

func dogPath(id any) string { return "/dogs/" + url.PathEscape(fmt.Sprint(id)) }

// vaccinate gives a dog every vaccine 1.1.0 requires, valid for a year.
// Before 1.1.0 it does nothing.
func vaccinate(t *suite.T, id any) {
	if t.Version().Before("1.1.0") {
		return
	}
	for _, typ := range []string{"rabies", "dhpp", "bordetella"} {
		addVaccination(t, id, typ, today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
	}
}

func addVaccination(t *suite.T, id any, typ string, administered, expires time.Time) obj {
	r := t.Do("POST", dogPath(id)+"/vaccinations", obj{
		"type":            typ,
		"administered_on": date(administered),
		"expires_on":      date(expires),
	})
	t.Status(r, 201)
	return r.Obj(t)
}

// readyDog registers a dog that is allowed to check in at this version.
func readyDog(t *suite.T, overrides obj) obj {
	d := createDog(t, overrides)
	vaccinate(t, d["id"])
	return d
}

// checkIn checks a dog in. From 1.2.0 every visit needs a free cage, and
// other tests fill cages, so a check-in that doesn't ask for a place gets a
// fresh room with room to spare.
func checkIn(t *suite.T, id any, body any) obj {
	ensureCage(t, body)
	r := t.Do("POST", dogPath(id)+"/check-in", body)
	t.Status(r, 201)
	return r.Obj(t)
}

func checkOut(t *suite.T, id any) obj {
	r := t.Do("POST", dogPath(id)+"/check-out", nil)
	t.Status(r, 200)
	return r.Obj(t)
}

func getDog(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", dogPath(id), nil)
	t.Status(r, 200)
	return r, r.Obj(t)
}

// listAll returns every item of a list endpoint, following pagination from
// 1.1.0 on, and the last response seen.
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
		var items []any
		var next any
		if t.Version().Before("1.1.0") {
			items = r.Arr(t)
		} else {
			body := r.Obj(t)
			items, _ = body["items"].([]any)
			next = body["next_cursor"]
		}
		for _, it := range items {
			if m, ok := it.(obj); ok {
				out = append(out, m)
			}
		}
		cursor, ok := next.(string)
		if !ok || cursor == "" {
			return out, last
		}
		query = cloneValues(query)
		query.Set("cursor", cursor)
		if query.Get("limit") == "" {
			query.Set("limit", "100")
		}
	}
	t.Fatalf(last, "pagination ends", "next_cursor eventually null", "more than 10000 pages")
	return nil, nil
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, vs := range v {
		out[k] = append([]string{}, vs...)
	}
	return out
}

func ids(items []obj) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, fmt.Sprint(it["id"]))
	}
	return out
}

func indexOf(xs []string, x string) int {
	for i, v := range xs {
		if v == x {
			return i
		}
	}
	return -1
}

func parseTime(s any) (time.Time, bool) {
	str, ok := s.(string)
	if !ok {
		return time.Time{}, false
	}
	tm, err := time.Parse(time.RFC3339Nano, str)
	return tm, err == nil
}

// ensureCage makes sure automatic placement can find a free large cage, from
// 1.2.0 on, unless body already names a room or cage.
func ensureCage(t *suite.T, body any) {
	if t.Version().Before("1.2.0") {
		return
	}
	if b, ok := body.(obj); ok && (b["room_id"] != nil || b["cage_id"] != nil) {
		return
	}
	createRoom(t, "large", "large")
}

// createRoom makes a room with cages of the given sizes, numbered in order.
func createRoom(t *suite.T, sizes ...string) obj {
	cages := make([]any, 0, len(sizes))
	for _, s := range sizes {
		cages = append(cages, obj{"size": s})
	}
	r := t.Do("POST", "/rooms", obj{"name": uniq("Room"), "cages": cages})
	t.Status(r, 201)
	return r.Obj(t)
}

func roomPath(id any) string { return "/rooms/" + url.PathEscape(fmt.Sprint(id)) }

// cage returns the room's cage with the given number (from 1).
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

// placeIn checks a ready dog into a specific cage.
func placeIn(t *suite.T, dogID any, c obj) obj {
	return checkIn(t, dogID, obj{"cage_id": c["id"]})
}

func init() {
	suite.AddCanary(suite.Canary{
		Since: "1.0.0", Until: "2.0.0",
		Write: func(t *suite.T) []suite.Record {
			var out []suite.Record
			for i := 0; i < 3; i++ {
				d := createDog(t, obj{"name": uniq("Keeper")})
				out = append(out, suite.Record{ID: fmt.Sprint(d["id"]), Name: fmt.Sprint(d["name"]), Species: "dog"})
			}
			return out
		},
		Check: func(t *suite.T, rs []suite.Record) {
			for _, rec := range rs {
				r, d := getDog(t, rec.ID)
				t.Equal(r, "a dog written earlier keeps its name", rec.Name, d["name"])
			}
		},
	})
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
