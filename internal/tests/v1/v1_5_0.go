package v1

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	ownerRule  = "Give either `owner_id` (an existing owner) or `owner` (name and phone), not both and not neither (`400 validation_failed`). An unknown `owner_id` is `422 unknown_owner`. An inline `owner` is matched to the existing owner with the same phone number, and that owner is used as it is: the inline name does not change it. When no owner has that phone number, a new owner is created from the inline details."
	phoneRule  = "Two phone numbers are the same when their digits are the same: `+358 40 123 4567`, `358401234567` and `(358) 40-123-4567` all name one owner. No two owners share a phone number."
	importRule = "The body is newline-delimited JSON: one `DogInput` object per line, at most 10,000 lines. Blank lines are skipped and not counted. Each line is imported or rejected on its own, by the same rules as `POST /dogs`, in order. Lines are numbered from 1, counting blank lines."
)

// phone is a phone number no other test (or run) uses, in a given format:
// the digits are what identify it.
func phone() string {
	return fmt.Sprintf("+1 555 %06d %04d", time.Now().UnixNano()%1_000_000, seq.Add(1)%10_000)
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
	return "(" + s[:1] + ") " + s[1:4] + "-" + s[4:]
}

func createOwner(t *suite.T, name, ph string) obj {
	r := t.Do("POST", "/owners", obj{"name": name, "phone": ph})
	t.Status(r, 201)
	o := r.Obj(t)
	if _, ok := o["id"].(string); !ok {
		t.Fatalf(r, "created owner has a string `id`", "a string id", show(o["id"]))
	}
	return o
}

func ownerPath(id any) string { return "/owners/" + url.PathEscape(fmt.Sprint(id)) }

// dogOf registers a dog for the owner with this id.
func dogOf(t *suite.T, ownerID any, overrides obj) obj {
	o := obj{"owner": nil, "owner_id": ownerID}
	for k, v := range overrides {
		o[k] = v
	}
	return createDog(t, o)
}

func init() {
	add(
		suite.Test{
			ID: "v1/owners/create", Since: "1.5.0",
			Title: "POST /owners registers an owner and returns it with 201",
			Rule:  "Register an owner.",
			Run: func(t *suite.T) {
				ph := phone()
				r := t.Do("POST", "/owners", obj{"name": "Grace Hopper", "phone": ph})
				t.Status(r, 201)
				o := r.Obj(t)
				t.Equal(r, "the name is stored", "Grace Hopper", o["name"])
				t.Equal(r, "the phone is shown as written", ph, o["phone"])
				t.True(r, "Location points at the new owner", strings.HasSuffix(r.Header.Get("Location"), ownerPath(o["id"])), ownerPath(o["id"]), r.Header.Get("Location"))
				r2 := t.Do("GET", ownerPath(o["id"]), nil)
				t.Status(r2, 200)
				t.Equal(r2, "GET returns the stored owner", o["name"], r2.Obj(t)["name"])
			},
		},
		suite.Test{
			ID: "v1/owners/phone-needs-digit", Since: "1.5.0",
			Title: "A phone number without a digit is 400 validation_failed",
			Rule:  "`phone` must contain at least one digit (`400 validation_failed`).",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/owners", obj{"name": "Nobody", "phone": "call me"}), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v1/owners/phone-taken", Since: "1.5.0",
			Title: "Registering an owner with a phone number someone has, written differently, is 409 phone_taken",
			Rule:  phoneRule + " A phone number another owner already has is `409 phone_taken`, with that owner's id in `details.owner_id`.",
			Run: func(t *suite.T) {
				ph := phone()
				first := createOwner(t, "Ada", ph)
				r := t.Do("POST", "/owners", obj{"name": "Ada again", "phone": reformat(ph)})
				t.Error(r, 409, "phone_taken")
				details, _ := r.Obj(t)["details"].(obj)
				t.Equal(r, "details.owner_id names the owner who has the number", first["id"], details["owner_id"])
			},
		},
		suite.Test{
			ID: "v1/owners/get-404", Since: "1.5.0",
			Title: "GET /owners/{owner_id} for an unknown owner is 404",
			Rule:  "The resource does not exist.",
			Run: func(t *suite.T) {
				t.Error(t.Do("GET", ownerPath("no-such-owner"), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/owners/replace-shows-on-dogs", Since: "1.5.0",
			Title: "A new phone number on an owner shows on every one of their dogs",
			Rule:  "Every dog of the owner shows the new details at once.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Alan", phone())
				a := dogOf(t, o["id"], nil)
				b := dogOf(t, o["id"], nil)
				ph := phone()
				r := t.Do("PUT", ownerPath(o["id"]), obj{"name": "Alan Turing", "phone": ph})
				t.Status(r, 200)
				for _, d := range []obj{a, b} {
					r2, got := getDog(t, d["id"])
					owner, _ := got["owner"].(obj)
					t.Equal(r2, "the dog's owner shows the new phone", ph, owner["phone"])
					t.Equal(r2, "the dog's owner shows the new name", "Alan Turing", owner["name"])
					t.Equal(r2, "the dog keeps its owner_id", o["id"], got["owner_id"])
				}
			},
		},
		suite.Test{
			ID: "v1/owners/replace-phone-taken", Since: "1.5.0",
			Title: "Changing an owner's phone to another owner's number is 409 phone_taken",
			Rule:  "A phone number another owner has is `409 phone_taken`.",
			Run: func(t *suite.T) {
				ph := phone()
				createOwner(t, "One", ph)
				two := createOwner(t, "Two", phone())
				t.Error(t.Do("PUT", ownerPath(two["id"]), obj{"name": "Two", "phone": reformat(ph)}), 409, "phone_taken")
			},
		},
		suite.Test{
			ID: "v1/owners/delete-with-dogs", Since: "1.5.0",
			Title: "An owner with dogs can't be removed (409 owner_has_dogs); without dogs they can",
			Rule:  "An owner who still has dogs can't be removed (`409 owner_has_dogs`).",
			Run: func(t *suite.T) {
				o := createOwner(t, "Busy", phone())
				d := dogOf(t, o["id"], nil)
				t.Error(t.Do("DELETE", ownerPath(o["id"]), nil), 409, "owner_has_dogs")
				t.Status(t.Do("DELETE", dogPath(d["id"]), nil), 204)
				t.Status(t.Do("DELETE", ownerPath(o["id"]), nil), 204)
				t.Error(t.Do("GET", ownerPath(o["id"]), nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/owners/find-by-phone", Since: "1.5.0",
			Title: "GET /owners?phone= finds the owner by digits, however the number is written",
			Rule:  phoneRule + " `phone`: only the owner with this phone number, compared by digits.",
			Run: func(t *suite.T) {
				ph := phone()
				o := createOwner(t, "Findable", ph)
				createOwner(t, "Other", phone())
				items, last := listAll(t, "/owners", url.Values{"phone": {reformat(ph)}})
				t.Equal(last, "exactly the owner with that number", []string{fmt.Sprint(o["id"])}, ids(items))
			},
		},
		suite.Test{
			ID: "v1/owners/list-pages", Since: "1.5.0",
			Title: "GET /owners pages through every owner",
			Rule:  "Owners ordered by `created_at` ascending, one page at a time.",
			Run: func(t *suite.T) {
				var want []string
				for i := 0; i < 3; i++ {
					want = append(want, fmt.Sprint(createOwner(t, "Paged", phone())["id"]))
				}
				items, last := listAll(t, "/owners", url.Values{"limit": {"2"}})
				got := ids(items)
				for _, id := range want {
					t.True(last, "every owner is listed", indexOf(got, id) >= 0, id, "missing")
				}
				t.True(last, "newer owners come later", indexOf(got, want[0]) < indexOf(got, want[2]), want[0]+" before "+want[2], strings.Join(got, ", "))
			},
		},
		suite.Test{
			ID: "v1/owners/dogs", Since: "1.5.0",
			Title: "GET /owners/{owner_id}/dogs lists that owner's dogs and no one else's",
			Rule:  "The owner's dogs ordered by `created_at` ascending, one page at a time.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Two dogs", phone())
				a := dogOf(t, o["id"], nil)
				b := dogOf(t, o["id"], nil)
				dogOf(t, createOwner(t, "Someone else", phone())["id"], nil)
				items, last := listAll(t, ownerPath(o["id"])+"/dogs", nil)
				t.Equal(last, "the owner's dogs, oldest first", []string{fmt.Sprint(a["id"]), fmt.Sprint(b["id"])}, ids(items))
			},
		},
		suite.Test{
			ID: "v1/owners/dogs-404", Since: "1.5.0",
			Title: "GET /owners/{owner_id}/dogs for an unknown owner is 404",
			Rule:  "The resource does not exist.",
			Run: func(t *suite.T) {
				t.Error(t.Do("GET", ownerPath("no-such-owner")+"/dogs", nil), 404, "not_found")
			},
		},
		suite.Test{
			ID: "v1/dogs/owner-id", Since: "1.5.0",
			Title: "A dog registered with owner_id shows that owner, inline and by id",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				ph := phone()
				o := createOwner(t, "Linus", ph)
				d := dogOf(t, o["id"], nil)
				t.Equal(nil, "owner_id is the owner's", o["id"], d["owner_id"])
				t.Equal(nil, "owner shows the owner's details", obj{"name": "Linus", "phone": ph}, d["owner"])
			},
		},
		suite.Test{
			ID: "v1/dogs/inline-owner-matches-phone", Since: "1.5.0",
			Title: "An inline owner with a known phone number, written differently, is that owner, name unchanged",
			Rule:  ownerRule + " " + phoneRule,
			Run: func(t *suite.T) {
				ph := phone()
				o := createOwner(t, "Margaret", ph)
				d := createDog(t, obj{"owner": obj{"name": "Maggie", "phone": reformat(ph)}})
				t.Equal(nil, "the dog belongs to the existing owner", o["id"], d["owner_id"])
				owner, _ := d["owner"].(obj)
				t.Equal(nil, "the inline name doesn't rename the owner", "Margaret", owner["name"])
				r := t.Do("GET", ownerPath(o["id"]), nil)
				t.Status(r, 200)
				t.Equal(r, "the owner record is unchanged", "Margaret", r.Obj(t)["name"])
			},
		},
		suite.Test{
			ID: "v1/dogs/inline-owner-new", Since: "1.5.0",
			Title: "An inline owner with a new phone number becomes a new owner",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				ph := phone()
				d := createDog(t, obj{"owner": obj{"name": "Barbara", "phone": ph}})
				id, ok := d["owner_id"].(string)
				t.Require(nil, "the dog has an owner_id", ok && id != "", "an id", show(d["owner_id"]))
				r := t.Do("GET", ownerPath(id), nil)
				t.Status(r, 200)
				t.Equal(r, "the new owner has the inline details", obj{"name": "Barbara", "phone": ph}, obj{"name": r.Obj(t)["name"], "phone": r.Obj(t)["phone"]})
			},
		},
		suite.Test{
			ID: "v1/dogs/owner-both", Since: "1.5.0",
			Title: "A dog with both owner and owner_id is 400 validation_failed",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				o := createOwner(t, "Both", phone())
				t.Error(t.Do("POST", "/dogs", dogInput(obj{"owner_id": o["id"]})), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v1/dogs/owner-neither", Since: "1.5.0",
			Title: "A dog with neither owner nor owner_id is 400 validation_failed",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/dogs", dogInput(obj{"owner": nil})), 400, "validation_failed")
			},
		},
		suite.Test{
			ID: "v1/dogs/owner-unknown", Since: "1.5.0",
			Title: "A dog with an unknown owner_id is 422 unknown_owner",
			Rule:  ownerRule,
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/dogs", dogInput(obj{"owner": nil, "owner_id": "no-such-owner"})), 422, "unknown_owner")
			},
		},
		suite.Test{
			ID: "v1/dogs/filter-owner", Since: "1.5.0",
			Title: "GET /dogs?owner_id= lists only that owner's dogs",
			Rule:  "`owner_id`: only this owner's dogs.",
			Run: func(t *suite.T) {
				o := createOwner(t, "Filter", phone())
				a := dogOf(t, o["id"], nil)
				dogOf(t, createOwner(t, "Not them", phone())["id"], nil)
				items, last := listAll(t, "/dogs", url.Values{"owner_id": {fmt.Sprint(o["id"])}})
				t.Equal(last, "only the owner's dog", []string{fmt.Sprint(a["id"])}, ids(items))
			},
		},
		suite.Test{
			ID: "v1/dogs/change-owner", Since: "1.5.0",
			Title: "Giving a dog another owner leaves the previous owner in place",
			Rule:  "Changing a dog's owner leaves the previous owner in place, even with no dogs left.",
			Run: func(t *suite.T) {
				before := createOwner(t, "Before", phone())
				after := createOwner(t, "After", phone())
				d := dogOf(t, before["id"], nil)
				r := t.Do("PUT", dogPath(d["id"]), dogInput(obj{"name": d["name"], "owner": nil, "owner_id": after["id"]}))
				t.Status(r, 200)
				t.Equal(r, "the dog has its new owner", after["id"], r.Obj(t)["owner_id"])
				t.Status(t.Do("GET", ownerPath(before["id"]), nil), 200)
				items, last := listAll(t, ownerPath(before["id"])+"/dogs", nil)
				t.Equal(last, "the previous owner has no dogs left", 0, len(items))
			},
		},

		// ---- POST /dogs/import ------------------------------------------
		suite.Test{
			ID: "v1/import/lines", Since: "1.5.0",
			Title: "POST /dogs/import imports good lines, rejects bad ones by line number, and skips blank lines",
			Rule:  importRule,
			Run: func(t *suite.T) {
				ph := phone()
				good := func(name string) string {
					return mustJSON(dogInput(obj{"name": name, "owner": obj{"name": "Importer", "phone": ph}}))
				}
				bad := mustJSON(dogInput(obj{"name": nil, "owner": obj{"name": "Importer", "phone": ph}}))
				body := good(uniq("Imp")) + "\n\n" + bad + "\n" + good(uniq("Imp")) + "\n"
				r := t.DoWith("POST", "/dogs/import", body, map[string]string{"Content-Type": "application/x-ndjson"})
				t.Status(r, 200)
				res := r.Obj(t)
				t.Equal(r, "two lines imported", 2, res["imported"])
				t.Equal(r, "one line rejected", 1, res["rejected"])
				errs, _ := res["errors"].([]any)
				t.Require(r, "one error entry", len(errs) == 1, "1", show(len(errs)))
				e, _ := errs[0].(obj)
				t.Equal(r, "the bad line is line 3, counting the blank line", 3, e["line"])
				t.Equal(r, "the bad line has POST /dogs's error code", "validation_failed", e["error"])
				owners, _ := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Require(r, "the imported dogs' owner exists", len(owners) == 1, "1 owner", show(len(owners)))
				dogs, last := listAll(t, ownerPath(owners[0]["id"])+"/dogs", nil)
				t.Equal(last, "both imported dogs are registered to one owner", 2, len(dogs))
			},
		},
		suite.Test{
			ID: "v1/import/owner-dedupe", Since: "1.5.0",
			Title: "Inline owners in one import match each other by phone, in order",
			Rule:  importRule + " An inline owner on line 7 matches the owner created by an inline owner on line 3.",
			Run: func(t *suite.T) {
				ph := phone()
				lines := []string{
					mustJSON(dogInput(obj{"owner": obj{"name": "First", "phone": ph}})),
					mustJSON(dogInput(obj{"owner": obj{"name": "Second", "phone": reformat(ph)}})),
				}
				r := t.DoWith("POST", "/dogs/import", strings.Join(lines, "\n"), map[string]string{"Content-Type": "application/x-ndjson"})
				t.Status(r, 200)
				t.Equal(r, "both lines imported", 2, r.Obj(t)["imported"])
				owners, last := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Require(last, "one owner for both dogs", len(owners) == 1, "1", show(len(owners)))
				t.Equal(last, "the first line's name wins", "First", owners[0]["name"])
			},
		},
		suite.Test{
			ID: "v1/import/too-many-lines", Since: "1.5.0",
			Title: "An import of more than 10,000 lines is 400 too_many_lines and imports nothing",
			Rule:  importRule + " More lines are rejected as a whole with `400 too_many_lines` and nothing is imported.",
			Run: func(t *suite.T) {
				ph := phone()
				line := mustJSON(dogInput(obj{"owner": obj{"name": "Flood", "phone": ph}}))
				var b strings.Builder
				for i := 0; i < 10_001; i++ {
					b.WriteString(line)
					b.WriteByte('\n')
				}
				t.Error(t.DoWith("POST", "/dogs/import", b.String(), map[string]string{"Content-Type": "application/x-ndjson"}), 400, "too_many_lines")
				owners, last := listAll(t, "/owners", url.Values{"phone": {ph}})
				t.Equal(last, "nothing was imported", 0, len(owners))
			},
		},
	)
}

func init() {
	suite.AddMigration(suite.Migration{
		To: "1.5.0", ID: "upgrade/1.5.0/owners-merged",
		Title: "Dogs registered before 1.5.0 whose owners share a phone number share one owner, named as on the oldest dog",
		Rule:  "Every existing dog has its own copy of an owner. Copies with the same phone number become one owner. When their names differ (a family sharing a phone), the name on the oldest dog wins.",
		Before: func(t *suite.T) map[string]string {
			ph := phone()
			a := createDog(t, obj{"owner": obj{"name": "Ann Older", "phone": ph}})
			b := createDog(t, obj{"owner": obj{"name": "Ann Newer", "phone": reformat(ph)}})
			c := createDog(t, obj{"owner": obj{"name": "Cid", "phone": phone()}})
			return map[string]string{"a": fmt.Sprint(a["id"]), "b": fmt.Sprint(b["id"]), "c": fmt.Sprint(c["id"]), "phone": ph}
		},
		After: func(t *suite.T, s map[string]string) {
			ra, a := getDog(t, s["a"])
			_, b := getDog(t, s["b"])
			_, c := getDog(t, s["c"])
			t.Equal(ra, "dogs whose owners had the same phone number share an owner_id", a["owner_id"], b["owner_id"])
			t.True(ra, "a dog with another phone number has another owner", a["owner_id"] != c["owner_id"], "different owner_ids", show(c["owner_id"]))
			owner, _ := b["owner"].(obj)
			t.Equal(ra, "the merged owner has the oldest dog's owner name", "Ann Older", owner["name"])
			owners, last := listAll(t, "/owners", url.Values{"phone": {s["phone"]}})
			t.Require(last, "one owner has the shared phone number", len(owners) == 1, "1", show(len(owners)))
			dogs, last := listAll(t, ownerPath(owners[0]["id"])+"/dogs", nil)
			t.Equal(last, "the merged owner has both dogs, oldest first", []string{s["a"], s["b"]}, ids(dogs))
		},
	})
}
