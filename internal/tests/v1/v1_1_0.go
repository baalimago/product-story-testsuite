package v1

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const vaccinatedRule = "A dog is fully vaccinated when, for each of `rabies`, `dhpp` and `bordetella`, it has at least one vaccination record whose `expires_on` is today (UTC) or later."

func init() {
	suite.Add(
		// ---- pagination --------------------------------------------------
		suite.Test{
			ID: "v1/dogs/list/paginated-envelope", Since: "1.1.0",
			Title: "GET /dogs returns {items, next_cursor} instead of a bare array",
			Rule:  "From 1.1.0 `GET /dogs` returns `{ \"items\": [...], \"next_cursor\": ... }`.",
			Run: func(t *suite.T) {
				createDog(t, nil)
				r := t.Do("GET", "/dogs", nil)
				t.Status(r, 200)
				body := r.Obj(t)
				_, isArr := body["items"].([]any)
				t.True(r, "`items` is an array", isArr, "an array", show(body["items"]))
				_, has := body["next_cursor"]
				t.True(r, "`next_cursor` is always present (null on the last page)", has, "present", "missing")
			},
		},
		suite.Test{
			ID: "v1/dogs/list/limit", Since: "1.1.0",
			Title: "GET /dogs?limit=2 returns at most 2 dogs and a cursor when there are more",
			Rule:  "`limit` is the page size; `next_cursor` is `null` only on the last page.",
			Run: func(t *suite.T) {
				for i := 0; i < 3; i++ {
					createDog(t, nil)
				}
				r := t.Do("GET", "/dogs?limit=2", nil)
				t.Status(r, 200)
				body := r.Obj(t)
				items, _ := body["items"].([]any)
				t.Equal(r, "a page holds exactly `limit` items when more exist", 2, len(items))
				_, ok := body["next_cursor"].(string)
				t.True(r, "next_cursor is a string when more dogs exist", ok, "a cursor string", show(body["next_cursor"]))
			},
		},
		suite.Test{
			ID: "v1/dogs/list/default-limit", Since: "1.1.0",
			Title: "GET /dogs without limit returns at most 20 dogs",
			Rule:  "`limit` defaults to 20.",
			Run: func(t *suite.T) {
				for i := 0; i < 21; i++ {
					createDog(t, nil)
				}
				r := t.Do("GET", "/dogs", nil)
				t.Status(r, 200)
				items, _ := r.Obj(t)["items"].([]any)
				t.Equal(r, "the default page size is 20", 20, len(items))
			},
		},
		suite.Test{
			ID: "v1/dogs/list/cursor-walks-all", Since: "1.1.0",
			Title: "Following next_cursor visits every dog exactly once, in order",
			Rule:  "Pages are consecutive slices of the list ordered by `created_at` ascending.",
			Run: func(t *suite.T) {
				var mine []string
				for i := 0; i < 5; i++ {
					mine = append(mine, createDog(t, nil)["id"].(string))
				}
				items, r := listAll(t, "/dogs", url.Values{"limit": {"2"}})
				all := ids(items)
				seen := map[string]int{}
				for _, id := range all {
					seen[id]++
				}
				for id, n := range seen {
					if n > 1 {
						t.True(r, "no dog appears on two pages", false, "each id once", fmt.Sprintf("%s appears %d times", id, n))
						break
					}
				}
				last := -1
				for _, id := range mine {
					i := indexOf(all, id)
					t.Require(r, "every dog is reachable by following next_cursor", i >= 0, "dog "+id+" listed", "missing")
					t.Require(r, "pages keep created_at order", i > last, "increasing positions", fmt.Sprint(i))
					last = i
				}
			},
		},
		badQuery("limit-zero", "limit=0", "?limit=0", "validation_failed"),
		badQuery("limit-too-big", "limit=101", "?limit=101", "validation_failed"),
		badQuery("limit-not-number", "limit=ten", "?limit=ten", "validation_failed"),
		badQuery("bad-cursor", "an unknown cursor", "?cursor=not-a-real-cursor", "invalid_cursor"),
		suite.Test{
			ID: "v1/visits/list/paginated", Since: "1.1.0",
			Title: "A dog's visits are paginated like dogs",
			Rule:  "`GET /dogs/{dog_id}/visits` takes `limit` and `cursor` and returns `{items, next_cursor}`.",
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				for i := 0; i < 3; i++ {
					checkIn(t, d["id"], nil)
					checkOut(t, d["id"])
				}
				r := t.Do("GET", dogPath(d["id"])+"/visits?limit=2", nil)
				t.Status(r, 200)
				body := r.Obj(t)
				items, _ := body["items"].([]any)
				t.Equal(r, "the first page of visits holds `limit` items", 2, len(items))
				all, r2 := listAll(t, dogPath(d["id"])+"/visits", url.Values{"limit": {"2"}})
				t.Equal(r2, "following the cursor returns all 3 visits", 3, len(all))
			},
		},

		// ---- filters -----------------------------------------------------
		suite.Test{
			ID: "v1/dogs/list/filter-vaccinated", Since: "1.1.0",
			Title: "GET /dogs?vaccinated=true|false filters on `vaccinated`",
			Rule:  "Only dogs whose `vaccinated` matches. Filters combine with AND.",
			Run: func(t *suite.T) {
				yes := readyDog(t, nil)["id"].(string)
				no := createDog(t, nil)["id"].(string)
				got, r := listAll(t, "/dogs", url.Values{"vaccinated": {"true"}})
				t.True(r, "vaccinated=true includes a fully vaccinated dog", indexOf(ids(got), yes) >= 0, "included", "missing")
				t.True(r, "vaccinated=true excludes an unvaccinated dog", indexOf(ids(got), no) < 0, "excluded", "included")
				for _, d := range got {
					if d["vaccinated"] != true {
						t.True(r, "every dog returned for vaccinated=true has vaccinated: true", false, "true", show(d["vaccinated"]))
						break
					}
				}
				got, r = listAll(t, "/dogs", url.Values{"vaccinated": {"false"}})
				t.True(r, "vaccinated=false includes an unvaccinated dog", indexOf(ids(got), no) >= 0, "included", "missing")
				t.True(r, "vaccinated=false excludes a vaccinated dog", indexOf(ids(got), yes) < 0, "excluded", "included")
			},
		},
		suite.Test{
			ID: "v1/dogs/list/filter-present", Since: "1.1.0",
			Title: "GET /dogs?present=true lists only checked-in dogs",
			Rule:  "Only dogs whose `checked_in` matches.",
			Run: func(t *suite.T) {
				in := readyDog(t, nil)["id"].(string)
				out := readyDog(t, nil)["id"].(string)
				checkIn(t, in, nil)
				got, r := listAll(t, "/dogs", url.Values{"present": {"true"}})
				t.True(r, "present=true includes a checked-in dog", indexOf(ids(got), in) >= 0, "included", "missing")
				t.True(r, "present=true excludes a dog that isn't in", indexOf(ids(got), out) < 0, "excluded", "included")
				got, r = listAll(t, "/dogs", url.Values{"present": {"true"}, "vaccinated": {"false"}})
				t.True(r, "filters combine with AND", indexOf(ids(got), in) < 0, "a vaccinated dog excluded by vaccinated=false", "included")
			},
		},

		// ---- vaccinations ------------------------------------------------
		suite.Test{
			ID: "v1/vaccinations/add/returns-record", Since: "1.1.0",
			Title: "POST /dogs/{dog_id}/vaccinations returns 201 with the record",
			Rule:  "Record a vaccination; `expires_on` must be after `administered_on`.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				in := obj{"type": "rabies", "administered_on": "2026-01-10", "expires_on": "2029-01-10"}
				r := t.Do("POST", dogPath(d["id"])+"/vaccinations", in)
				t.Status(r, 201)
				v := r.Obj(t)
				for k, want := range in {
					t.Equal(r, "the record echoes `"+k+"`", want, v[k])
				}
				t.Equal(r, "the record belongs to the dog", d["id"], v["dog_id"])
			},
		},
		badVaccination("expires-before", "`expires_on` before `administered_on`", obj{"type": "rabies", "administered_on": "2026-05-01", "expires_on": "2026-04-01"}),
		badVaccination("expires-same-day", "`expires_on` equal to `administered_on`", obj{"type": "rabies", "administered_on": "2026-05-01", "expires_on": "2026-05-01"}),
		badVaccination("bad-type", "an unknown vaccine type", obj{"type": "flu", "administered_on": "2026-05-01", "expires_on": "2027-05-01"}),
		badVaccination("missing-date", "a missing `expires_on`", obj{"type": "dhpp", "administered_on": "2026-05-01"}),
		suite.Test{
			ID: "v1/vaccinations/add/unknown-dog-404", Since: "1.1.0",
			Title: "Vaccinating an unknown dog is 404 not_found",
			Rule:  "Unknown dogs are `404` with code `not_found`.",
			Run: func(t *suite.T) {
				r := t.Do("POST", dogPath("does-not-exist")+"/vaccinations",
					obj{"type": "rabies", "administered_on": "2026-01-10", "expires_on": "2029-01-10"})
				t.Error(r, 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/vaccinations/list/newest-first", Since: "1.1.0",
			Title: "Vaccinations are listed by administered_on, newest first, expired ones included",
			Rule:  "All records, expired ones included, ordered by `administered_on` descending.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				old := addVaccination(t, d["id"], "rabies", today().AddDate(-3, 0, 0), today().AddDate(-2, 0, 0))
				mid := addVaccination(t, d["id"], "dhpp", today().AddDate(0, -6, 0), today().AddDate(1, 0, 0))
				recent := addVaccination(t, d["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(2, 0, 0))
				r := t.Do("GET", dogPath(d["id"])+"/vaccinations", nil)
				t.Status(r, 200)
				var got []obj
				for _, it := range r.Arr(t) {
					if m, ok := it.(obj); ok {
						got = append(got, m)
					}
				}
				t.Equal(r, "vaccinations are ordered by administered_on descending",
					[]string{recent["id"].(string), mid["id"].(string), old["id"].(string)}, ids(got))
			},
		},
		suite.Test{
			ID: "v1/vaccinations/delete/removes", Since: "1.1.0",
			Title: "DELETE a vaccination returns 204 and it's gone",
			Rule:  "`DELETE /dogs/{dog_id}/vaccinations/{vaccination_id}` deletes the record.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				v := addVaccination(t, d["id"], "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				t.Status(t.Do("DELETE", dogPath(d["id"])+"/vaccinations/"+v["id"].(string), nil), 204)
				r := t.Do("GET", dogPath(d["id"])+"/vaccinations", nil)
				t.Status(r, 200)
				t.Equal(r, "a deleted vaccination is not listed", 0, len(r.Arr(t)))
				t.Error(t.Do("DELETE", dogPath(d["id"])+"/vaccinations/"+v["id"].(string), nil), 404, "not_found")
			},
		},

		// ---- vaccinated flag --------------------------------------------
		vaccinatedCase("none", "with no vaccinations", false, nil),
		vaccinatedCase("two-of-three", "with only rabies and dhpp", false, func(t *suite.T, id any) {
			addVaccination(t, id, "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "dhpp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
		}),
		vaccinatedCase("one-expired", "whose bordetella expired yesterday", false, func(t *suite.T, id any) {
			addVaccination(t, id, "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "dhpp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "bordetella", today().AddDate(-1, 0, 0), today().AddDate(0, 0, -1))
		}),
		vaccinatedCase("expires-today", "whose bordetella expires today", true, func(t *suite.T, id any) {
			addVaccination(t, id, "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "dhpp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "bordetella", today().AddDate(-1, 0, 0), today())
		}),
		vaccinatedCase("expired-then-renewed", "with an expired and a current bordetella", true, func(t *suite.T, id any) {
			addVaccination(t, id, "rabies", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "dhpp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
			addVaccination(t, id, "bordetella", today().AddDate(-2, 0, 0), today().AddDate(-1, 0, 0))
			addVaccination(t, id, "bordetella", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
		}),
		vaccinatedCase("all-three", "with all three current", true, func(t *suite.T, id any) { vaccinate(t, id) }),

		// ---- check-in requires vaccination ------------------------------
		suite.Test{
			ID: "v1/visits/check-in/vaccination-missing", Since: "1.1.0",
			Title: "Checking in an unvaccinated dog is 409 vaccination_missing listing what's missing",
			Rule:  "Fails with `409` and code `vaccination_missing` if the dog is not fully vaccinated. `details.missing` lists the vaccine types that are absent or expired, in the order `rabies`, `dhpp`, `bordetella`.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				addVaccination(t, d["id"], "dhpp", today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
				addVaccination(t, d["id"], "bordetella", today().AddDate(-1, 0, 0), today().AddDate(0, 0, -1))
				r := t.Do("POST", dogPath(d["id"])+"/check-in", nil)
				t.Error(r, 409, "vaccination_missing")
				details, _ := r.Obj(t)["details"].(obj)
				t.Equal(r, "details.missing lists absent and expired vaccines in order", []string{"rabies", "bordetella"}, details["missing"])
				r2, again := getDog(t, d["id"])
				t.Equal(r2, "a refused check-in leaves the dog not checked in", false, again["checked_in"])
			},
		},
		suite.Test{
			ID: "v1/visits/check-in/vaccination-ok", Since: "1.1.0",
			Title: "A fully vaccinated dog can check in",
			Rule:  vaccinatedRule,
			Run: func(t *suite.T) {
				d := readyDog(t, nil)
				checkIn(t, d["id"], nil)
			},
		},
		suite.Test{
			ID: "v1/visits/check-in/open-visit-survives-deletion", Since: "1.1.0",
			Title: "Deleting a vaccination doesn't affect a visit that is already open",
			Rule:  "Deleting a record does not affect a visit that is already open.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				var rabies obj
				for _, typ := range []string{"rabies", "dhpp", "bordetella"} {
					v := addVaccination(t, d["id"], typ, today().AddDate(0, -1, 0), today().AddDate(1, 0, 0))
					if typ == "rabies" {
						rabies = v
					}
				}
				checkIn(t, d["id"], nil)
				t.Status(t.Do("DELETE", dogPath(d["id"])+"/vaccinations/"+rabies["id"].(string), nil), 204)
				r, again := getDog(t, d["id"])
				t.Equal(r, "the dog is still checked in", true, again["checked_in"])
				t.Equal(r, "the dog is no longer vaccinated", false, again["vaccinated"])
				checkOut(t, d["id"])
			},
		},
	)
}

func badQuery(slug, what, query, code string) suite.Test {
	return suite.Test{
		ID: "v1/dogs/list/rejects-" + slug, Since: "1.1.0",
		Title: "GET /dogs rejects " + what + " with 400 " + code,
		Rule:  "`limit` outside 1 to 100 is rejected with `400`; an unknown or malformed cursor is `400` with code `invalid_cursor`.",
		Run: func(t *suite.T) {
			t.Error(t.Do("GET", "/dogs"+query, nil), 400, code)
		},
	}
}

func badVaccination(slug, what string, body obj) suite.Test {
	return suite.Test{
		ID: "v1/vaccinations/add/rejects-" + slug, Since: "1.1.0",
		Title: "Recording a vaccination with " + what + " is 400 validation_failed",
		Rule:  "`expires_on` must be after `administered_on`; `type` is one of `rabies`, `dhpp`, `bordetella`.",
		Run: func(t *suite.T) {
			d := createDog(t, nil)
			t.Error(t.Do("POST", dogPath(d["id"])+"/vaccinations", body), 400, "validation_failed")
		},
	}
}

func vaccinatedCase(slug, what string, want bool, setup func(t *suite.T, id any)) suite.Test {
	return suite.Test{
		ID: "v1/vaccinations/flag/" + slug, Since: "1.1.0",
		Title: fmt.Sprintf("A dog %s has vaccinated: %v", what, want),
		Rule:  vaccinatedRule,
		Run: func(t *suite.T) {
			d := createDog(t, nil)
			if setup != nil {
				setup(t, d["id"])
			}
			r, got := getDog(t, d["id"])
			t.Equal(r, fmt.Sprintf("a dog %s has vaccinated: %v", what, want), want, got["vaccinated"])
		},
	}
}
