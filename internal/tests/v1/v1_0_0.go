package v1

import (
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

func init() {
	add(
		suite.Test{
			ID: "v1/health/ok", Since: "1.0.0", Until: "2.0.0", // /v1/health is in no spec
			Title: "GET /health returns {\"status\":\"ok\"}",
			Rule:  "`GET /health` returns `200` with `{\"status\": \"ok\"}` once the service accepts traffic.",
			Run: func(t *suite.T) {
				r := t.Do("GET", "/health", nil)
				t.Status(r, 200)
				t.Equal(r, "health status is \"ok\"", "ok", r.Obj(t)["status"])
			},
		},

		// ---- create ------------------------------------------------------
		suite.Test{
			ID: "v1/dogs/create/returns-dog", Since: "1.0.0",
			Title: "POST /dogs returns 201 with the dog, its id and a Location header",
			Rule:  "`POST /dogs` registers a dog and returns `201` with the dog and a `Location` header `/dogs/{dog_id}`.",
			Run: func(t *suite.T) {
				in := dogInput(obj{"birth_date": "2020-05-17", "notes": "likes tennis balls"})
				r := t.Do("POST", "/dogs", in)
				t.Status(r, 201)
				d := r.Obj(t)
				for _, k := range []string{"name", "breed", "birth_date", "sex", "neutered", "owner", "notes"} {
					t.Equal(r, "created dog echoes `"+k+"` from the request", in[k], d[k])
				}
				t.Equal(r, "a new dog is not checked in", false, d["checked_in"])
				id, _ := d["id"].(string)
				created(t, r, "Location header points at the new dog", "/dogs/"+id)
				ca, ok1 := parseTime(d["created_at"])
				ua, ok2 := parseTime(d["updated_at"])
				t.True(r, "created_at and updated_at are RFC 3339 timestamps", ok1 && ok2, "two RFC 3339 timestamps",
					"created_at="+show(d["created_at"])+", updated_at="+show(d["updated_at"]))
				if ok1 && ok2 {
					// Not "equal": a service that reads the clock twice differs by a
					// microsecond now and then, and the test would fail by chance.
					t.True(r, "a new dog's updated_at is not before its created_at", !ua.Before(ca), ">= "+show(d["created_at"]), show(d["updated_at"]))
				}
			},
		},
		suite.Test{
			ID: "v1/dogs/create/optional-fields-null", Since: "1.0.0",
			Title: "Omitted optional fields come back as null",
			Rule:  "`breed`, `birth_date` and `notes` are optional and nullable; the response always includes them.",
			Run: func(t *suite.T) {
				r := t.Do("POST", "/dogs", dogInput(obj{"breed": nil}))
				t.Status(r, 201)
				d := r.Obj(t)
				for _, k := range []string{"breed", "birth_date", "notes"} {
					v, present := d[k]
					actual := show(v)
					if !present {
						actual = "(field missing)"
					}
					t.True(r, "omitted `"+k+"` is present and null", present && v == nil, "null", actual)
				}
			},
		},
		suite.Test{
			ID: "v1/dogs/create/ids-unique", Since: "1.0.0",
			Title: "Two dogs with the same details get different ids",
			Rule:  "IDs are server-generated strings.",
			Run: func(t *suite.T) {
				in := dogInput(nil)
				r1 := t.Do("POST", "/dogs", in)
				t.Status(r1, 201)
				r2 := t.Do("POST", "/dogs", in)
				t.Status(r2, 201)
				t.True(r2, "the second dog's id differs from the first", r1.Obj(t)["id"] != r2.Obj(t)["id"],
					"a different id", show(r2.Obj(t)["id"]))
			},
		},
		invalidCreate("missing-name", "a dog without `name`", dogInput(obj{"name": nil})),
		invalidCreate("empty-name", "a dog with an empty `name`", dogInput(obj{"name": ""})),
		invalidCreate("bad-sex", "a dog with `sex` not male or female", dogInput(obj{"sex": "unknown"})),
		invalidCreate("missing-neutered", "a dog without `neutered`", dogInput(obj{"neutered": nil})),
		invalidCreate("neutered-not-bool", "a dog with `neutered` as a string", dogInput(obj{"neutered": "yes"})),
		invalidCreate("missing-owner-phone", "an owner without `phone`", dogInput(obj{"owner": obj{"name": "Ada"}})),
		invalidCreate("unknown-field", "a body with a field the spec doesn't define", dogInput(obj{"colour": "brown"})),
		invalidCreate("future-birth-date", "a `birth_date` in the future", dogInput(obj{"birth_date": "2999-01-01"})),
		invalidCreate("bad-birth-date", "a `birth_date` that isn't a date", dogInput(obj{"birth_date": "17/05/2020"})),
		invalidCreate("not-json", "a body that isn't JSON", "{name: Rex"),
		invalidCreate("name-too-long", "a `name` over 100 characters", dogInput(obj{"name": string(make101())})),

		// ---- read --------------------------------------------------------
		suite.Test{
			ID: "v1/dogs/get/returns-created", Since: "1.0.0",
			Title: "GET /dogs/{dog_id} returns what POST returned",
			Rule:  "`GET /dogs/{dog_id}` returns the dog.",
			Run: func(t *suite.T) {
				created := createDog(t, obj{"notes": "shy"})
				r, d := getDog(t, created["id"])
				for _, k := range []string{"id", "name", "breed", "sex", "neutered", "owner", "notes", "created_at"} {
					t.Equal(r, "GET returns the same `"+k+"` as POST", created[k], d[k])
				}
			},
		},
		suite.Test{
			ID: "v1/dogs/get/unknown-404", Since: "1.0.0",
			Title: "GET /dogs/{dog_id} for an unknown id is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("GET", dogPath("does-not-exist"), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/dogs/list/array", Since: "1.0.0", Until: "1.1.0",
			Title: "GET /dogs returns a JSON array of dogs",
			Rule:  "`GET /dogs` returns every registered dog as an array.",
			Run: func(t *suite.T) {
				createDog(t, nil)
				r := t.Do("GET", "/dogs", nil)
				t.Status(r, 200)
				r.Arr(t)
			},
		},
		suite.Test{
			ID: "v1/dogs/list/created-order", Since: "1.0.0",
			Title: "GET /dogs lists dogs oldest first",
			Rule:  "Dogs are ordered by `created_at` ascending.",
			Run: func(t *suite.T) {
				a := createDog(t, nil)
				b := createDog(t, nil)
				items, r := listAll(t, "/dogs", nil)
				all := ids(items)
				ia, ib := indexOf(all, a["id"].(string)), indexOf(all, b["id"].(string))
				t.Require(r, "both newly created dogs are listed", ia >= 0 && ib >= 0, "both ids in the list", show(all[max(0, len(all)-5):]))
				t.True(r, "the dog created first is listed first", ia < ib, "index of first < index of second",
					show(map[string]int{"first": ia, "second": ib}))
			},
		},

		// ---- replace -----------------------------------------------------
		suite.Test{
			ID: "v1/dogs/put/replaces", Since: "1.0.0",
			Title: "PUT /dogs/{dog_id} replaces fields and clears omitted optional ones",
			Rule:  "`PUT` replaces all writable fields. Omitted optional fields are cleared. `id` and `created_at` don't change.",
			Run: func(t *suite.T) {
				d := createDog(t, obj{"notes": "old notes", "breed": "Beagle"})
				in := dogInput(obj{"name": "Renamed", "breed": nil, "neutered": false})
				r := t.Do("PUT", dogPath(d["id"]), in)
				t.Status(r, 200)
				got := r.Obj(t)
				t.Equal(r, "PUT updates `name`", "Renamed", got["name"])
				t.Equal(r, "PUT updates `neutered`", false, got["neutered"])
				t.Equal(r, "PUT clears omitted `breed` to null", nil, got["breed"])
				t.Equal(r, "PUT clears omitted `notes` to null", nil, got["notes"])
				t.Equal(r, "PUT keeps `id`", d["id"], got["id"])
				t.Equal(r, "PUT keeps `created_at`", d["created_at"], got["created_at"])
				ca, _ := parseTime(got["created_at"])
				ua, ok := parseTime(got["updated_at"])
				t.True(r, "updated_at is not before created_at after PUT", ok && !ua.Before(ca), ">= "+show(got["created_at"]), show(got["updated_at"]))
				r2, again := getDog(t, d["id"])
				t.Equal(r2, "GET after PUT shows the new name", "Renamed", again["name"])
			},
		},
		suite.Test{
			ID: "v1/dogs/put/unknown-404", Since: "1.0.0",
			Title: "PUT for an unknown dog is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("PUT", dogPath("does-not-exist"), dogInput(nil)), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/dogs/put/invalid-400", Since: "1.0.0",
			Title: "PUT with an invalid body is 400 and changes nothing",
			Rule:  "Invalid bodies are `400` with code `validation_failed`.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				t.Error(t.Do("PUT", dogPath(d["id"]), dogInput(obj{"sex": "other"})), 400, "validation_failed")
				r, again := getDog(t, d["id"])
				t.Equal(r, "a rejected PUT leaves the dog unchanged", d["sex"], again["sex"])
			},
		},

		// ---- delete ------------------------------------------------------
		suite.Test{
			ID: "v1/dogs/delete/removes", Since: "1.0.0",
			Title: "DELETE /dogs/{dog_id} returns 204 and the dog is gone",
			Rule:  "`DELETE` removes the dog from the register.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				t.Status(t.Do("DELETE", dogPath(d["id"]), nil), 204)
				t.Error(t.Do("GET", dogPath(d["id"]), nil), 404, "not_found")
				items, r := listAll(t, "/dogs", nil)
				t.True(r, "a deleted dog is not listed", indexOf(ids(items), d["id"].(string)) < 0, "absent", "still listed")
			},
		},
		suite.Test{
			ID: "v1/dogs/delete/unknown-404", Since: "1.0.0",
			Title: "DELETE for an unknown dog is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("DELETE", dogPath("does-not-exist"), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/dogs/delete/checked-in-409", Since: "1.0.0",
			Title: "A checked-in dog can't be deleted",
			Rule:  "A dog that is currently checked in cannot be deleted (`409`, code `dog_checked_in`).",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("DELETE", dogPath(d["id"]), nil), 409, "dog_checked_in")
				getDog(t, d["id"])
			},
		},
		suite.Test{
			ID: "v1/dogs/delete/removes-visits", Since: "1.0.0",
			Title: "Deleting a dog deletes its visit history",
			Rule:  "Deleting a dog also deletes its visit history.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				checkOut(t, d["id"])
				t.Status(t.Do("DELETE", dogPath(d["id"]), nil), 204)
				t.Error(t.Do("GET", dogPath(d["id"])+"/visits", nil), 404, "not_found")
			},
		},

		// ---- check-in / check-out ---------------------------------------
		suite.Test{
			ID: "v1/visits/check-in/opens-visit", Since: "1.0.0",
			Title: "Check-in returns 201 with an open visit and marks the dog checked in",
			Rule:  "Check-in starts a new visit. `checked_out_at` is `null` while the visit is open; `checked_in` is true while the dog has an open visit.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				ensureCage(t, nil)
				r := t.Do("POST", dogPath(d["id"])+"/check-in", obj{"dropped_off_by": "Grace"})
				t.Status(r, 201)
				v := r.Obj(t)
				t.Equal(r, "the visit belongs to the dog", d["id"], v["dog_id"])
				t.Equal(r, "an open visit has checked_out_at null", nil, v["checked_out_at"])
				t.Equal(r, "the visit records dropped_off_by", "Grace", v["dropped_off_by"])
				_, ok := parseTime(v["checked_in_at"])
				t.True(r, "checked_in_at is an RFC 3339 timestamp", ok, "a timestamp", show(v["checked_in_at"]))
				r2, again := getDog(t, d["id"])
				t.Equal(r2, "after check-in the dog shows checked_in: true", true, again["checked_in"])
			},
		},
		suite.Test{
			ID: "v1/visits/check-in/no-body", Since: "1.0.0",
			Title: "Check-in works without a request body",
			Rule:  "The check-in request body is optional.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				v := checkIn(t, d["id"], nil)
				if _, ok := v["dropped_off_by"]; ok {
					t.Equal(nil, "dropped_off_by is null when not given", nil, v["dropped_off_by"])
				}
			},
		},
		suite.Test{
			ID: "v1/visits/check-in/twice-409", Since: "1.0.0",
			Title: "Checking in a dog that is already in is 409 already_checked_in",
			Rule:  "Fails with `409` and code `already_checked_in` if the dog already has an open visit.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/check-in", nil), 409, "already_checked_in")
			},
		},
		suite.Test{
			ID: "v1/visits/check-in/unknown-404", Since: "1.0.0",
			Title: "Checking in an unknown dog is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", dogPath("does-not-exist")+"/check-in", nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/visits/check-out/closes-visit", Since: "1.0.0",
			Title: "Check-out closes the open visit and marks the dog not checked in",
			Rule:  "Check-out closes the dog's open visit.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				opened := checkIn(t, d["id"], nil)
				r := t.Do("POST", dogPath(d["id"])+"/check-out", nil)
				t.Status(r, 200)
				v := r.Obj(t)
				t.Equal(r, "check-out returns the same visit that check-in opened", opened["id"], v["id"])
				in, ok1 := parseTime(v["checked_in_at"])
				out, ok2 := parseTime(v["checked_out_at"])
				t.True(r, "a closed visit has checked_out_at not before checked_in_at", ok1 && ok2 && !out.Before(in),
					"checked_out_at >= checked_in_at", show(v["checked_out_at"]))
				r2, again := getDog(t, d["id"])
				t.Equal(r2, "after check-out the dog shows checked_in: false", false, again["checked_in"])
			},
		},
		suite.Test{
			ID: "v1/visits/check-out/not-in-409", Since: "1.0.0",
			Title: "Checking out a dog that isn't in is 409 not_checked_in",
			Rule:  "Fails with `409` and code `not_checked_in` if the dog has no open visit.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				t.Error(t.Do("POST", dogPath(d["id"])+"/check-out", nil), 409, "not_checked_in")
			},
		},
		suite.Test{
			ID: "v1/visits/list/newest-first", Since: "1.0.0",
			Title: "A dog's visits are listed newest first",
			Rule:  "Visits are ordered by `checked_in_at` descending (most recent first).",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				first := checkIn(t, d["id"], nil)
				checkOut(t, d["id"])
				second := checkIn(t, d["id"], nil)
				items, r := listAll(t, dogPath(d["id"])+"/visits", nil)
				t.Equal(r, "visits are listed newest first", []string{second["id"].(string), first["id"].(string)}, ids(items))
			},
		},
		suite.Test{
			ID: "v1/visits/list/unknown-404", Since: "1.0.0",
			Title: "Visits of an unknown dog are 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("GET", dogPath("does-not-exist")+"/visits", nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/visits/list/empty", Since: "1.0.0",
			Title: "A dog with no visits has an empty visit list",
			Rule:  "`GET /dogs/{dog_id}/visits` lists the dog's visits.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				items, r := listAll(t, dogPath(d["id"])+"/visits", url.Values{})
				t.Equal(r, "a new dog has no visits", 0, len(items))
			},
		},
	)
}

func invalidCreate(slug, what string, body any) suite.Test {
	return suite.Test{
		ID: "v1/dogs/create/rejects-" + slug, Since: "1.0.0",
		Title: "POST /dogs rejects " + what + " with 400 validation_failed",
		Rule:  "Invalid request bodies are rejected with `400` and code `validation_failed`.",
		Run: func(t *suite.T) {
			t.Error(t.Do("POST", "/dogs", body), 400, "validation_failed")
		},
	}
}

func make101() []byte {
	b := make([]byte, 101)
	for i := range b {
		b[i] = 'a'
	}
	return b
}

func show(v any) string { return suite.Show(v) }
