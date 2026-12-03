package animals

// Tests for 2.3.0: an owner has a list of phone numbers (`phones`) where
// there was one `phone`.

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	sincePhones = "2.3.0"
	phonesRule  = "An owner has one to five phone numbers, `phones`; the first is the primary one. Each must contain a digit, and no two in one list may have the same digits (`400 validation_failed`). `phone` in a request is `400 validation_failed`."
	takenRule   = "No two owners share a phone number, whichever place it has in their lists (`409 phone_taken`, with the owner who has it in `owner_id`). When several of the numbers sent are taken, `owner_id` is the owner of the first of them in the list. `GET /owners?phone=...` finds the owner who has that number, primary or not, compared by digits."
	inlineRule  = "An inline `owner` is matched to the existing owner who has any of its phone numbers, and that owner is used as it is: the inline name and numbers do not change it. When its numbers belong to more than one owner the request fails with `409 owner_ambiguous`. When no owner has any of its numbers, a new owner is created from the inline details."
	v1PhoneRule = "`/v1` knows one phone number per owner: an owner's `phone` there is their primary number; lookups and inline owners match by any of an owner's numbers, and a number any owner has is `409 phone_taken`; `POST /v1/owners` makes an owner with that one number; `PUT /v1/owners/{owner_id}` replaces the primary number and keeps the rest of the list after it, in its order, except a number with the same digits as the given one."
	phonesUp    = "Each owner's `phone` becomes the only entry of their `phones`. Audit entries from before 2.3.0 stay as they were, with `phone`."
)

// ownerWith registers an owner with these numbers (2.3.0 on).
func ownerWith(t *suite.T, name string, phones ...string) obj {
	r := t.Do("POST", "/owners", obj{"name": name, "phones": list(phones)})
	t.Status(r, 201)
	return r.Obj(t)
}

func list(ss []string) []any {
	out := make([]any, 0, len(ss))
	for _, s := range ss {
		out = append(out, s)
	}
	return out
}

func getOwner(t *suite.T, id any) (*suite.Resp, obj) {
	r := t.Do("GET", ownerPath(id), nil)
	t.Status(r, 200)
	return r, r.Obj(t)
}

// ownersByPhone are the ids of the owners GET /owners?phone= finds.
func ownersByPhone(t *suite.T, ph string) ([]string, *suite.Resp) {
	items, last := listAll(t, "/owners", url.Values{"phone": {ph}})
	return ids(items), last
}

func phoneTest(slug, title, rule string, run func(t *suite.T)) suite.Test {
	return suite.Test{ID: "v2/phones/" + slug, Since: sincePhones, Title: title, Rule: rule, Run: run}
}

func v1Path(parts ...any) string {
	p := "/v1"
	for _, x := range parts {
		p += "/" + url.PathEscape(fmt.Sprint(x))
	}
	return p
}

func init() {
	suite.Add(
		phoneTest("create", "An owner registered with two numbers shows both, in order, and no phone field", phonesRule, func(t *suite.T) {
			a, b := phone(), phone()
			o := ownerWith(t, "Two Phones", a, b)
			t.Equal(nil, "phones as written, in order", []any{a, b}, o["phones"])
			r, got := getOwner(t, o["id"])
			t.Equal(r, "phones as written, in order", []any{a, b}, got["phones"])
			_, old := got["phone"]
			t.True(r, "there is no `phone` field", !old, "no phone", show(got["phone"]))
		}),
		phoneTest("rejects", "A phone field, an empty list, six numbers, a number twice or a number without a digit is 400 validation_failed", phonesRule, func(t *suite.T) {
			a := phone()
			six := []any{}
			for i := 0; i < 6; i++ {
				six = append(six, phone())
			}
			for _, body := range []obj{
				{"name": "Old Shape", "phone": a},
				{"name": "Empty", "phones": []any{}},
				{"name": "Six", "phones": six},
				{"name": "Twice", "phones": []any{a, reformat(a)}},
				{"name": "No Digit", "phones": []any{a, "call me"}},
				{"name": "No List"},
			} {
				t.Error(t.Do("POST", "/owners", body), 400, "validation_failed")
			}
			found, last := ownersByPhone(t, a)
			t.Equal(last, "none of them was registered", []string{}, found)
		}),
		phoneTest("five", "An owner can have five numbers", phonesRule, func(t *suite.T) {
			ps := []string{phone(), phone(), phone(), phone(), phone()}
			o := ownerWith(t, "Five", ps...)
			t.Equal(nil, "all five, in order", list(ps), o["phones"])
		}),
		phoneTest("lookup-any", "GET /owners?phone finds an owner by a number that is not their primary one, written differently", takenRule, func(t *suite.T) {
			a, b := phone(), phone()
			o := ownerWith(t, "Lookup", a, b)
			found, last := ownersByPhone(t, reformat(b))
			t.Equal(last, "the owner, by their second number", []string{fmt.Sprint(o["id"])}, found)
		}),
		phoneTest("taken-any", "A number another owner has in second place is 409 phone_taken", takenRule, func(t *suite.T) {
			a, b := phone(), phone()
			o := ownerWith(t, "Has Two", a, b)
			r := t.Do("POST", "/owners", obj{"name": "Wants One", "phones": []any{phone(), reformat(b)}})
			t.Error(r, 409, "phone_taken")
			t.Equal(r, "the problem names the owner who has the number", o["id"], r.Obj(t)["owner_id"])
		}),
		phoneTest("taken-first", "When two of the numbers are taken, owner_id is the owner of the first of them in the list", takenRule, func(t *suite.T) {
			a, b := phone(), phone()
			ownerWith(t, "A", a)
			second := ownerWith(t, "B", b)
			r := t.Do("POST", "/owners", obj{"name": "Greedy", "phones": []any{phone(), b, a}})
			t.Error(r, 409, "phone_taken")
			t.Equal(r, "the owner of the first taken number", second["id"], r.Obj(t)["owner_id"])
		}),
		phoneTest("replace", "PUT /owners replaces the whole list: dropped numbers are free again, and an owner may reorder their own", "`PUT /owners/{owner_id}`: `phones` replaces the whole list. "+takenRule, func(t *suite.T) {
			a, b, c := phone(), phone(), phone()
			o := ownerWith(t, "Replace", a, b)
			r := t.Do("PUT", ownerPath(o["id"]), obj{"name": "Replace", "phones": []any{b, a}})
			t.Status(r, 200)
			t.Equal(r, "their own numbers in a new order", []any{b, a}, r.Obj(t)["phones"])
			r = t.Do("PUT", ownerPath(o["id"]), obj{"name": "Replace", "phones": []any{c}})
			t.Status(r, 200)
			t.Equal(r, "the new list", []any{c}, r.Obj(t)["phones"])
			found, last := ownersByPhone(t, a)
			t.Equal(last, "nobody has the dropped number", []string{}, found)
			other := ownerWith(t, "Takes It", a)
			found, last = ownersByPhone(t, a)
			t.Equal(last, "another owner can take the dropped number", []string{fmt.Sprint(other["id"])}, found)
		}),
		phoneTest("replace-taken", "PUT /owners with a number another owner has is 409 phone_taken and changes nothing", takenRule, func(t *suite.T) {
			a, b := phone(), phone()
			o := ownerWith(t, "Keeps", a)
			other := ownerWith(t, "Has", b)
			r := t.Do("PUT", ownerPath(o["id"]), obj{"name": "Keeps", "phones": []any{a, reformat(b)}})
			t.Error(r, 409, "phone_taken")
			t.Equal(r, "the problem names the owner who has the number", other["id"], r.Obj(t)["owner_id"])
			r2, got := getOwner(t, o["id"])
			t.Equal(r2, "the owner's list is unchanged", []any{a}, got["phones"])
		}),
		phoneTest("on-animals", "A dog and a cat show their owner's phones, also after the list is replaced", phonesRule+" Every animal of the owner shows the new details at once.", func(t *suite.T) {
			a, b, c := phone(), phone(), phone()
			o := ownerWith(t, "Shown", a, b)
			d, k := of(t, "dog", o["id"], nil), of(t, "cat", o["id"], nil)
			for _, x := range []obj{d, k} {
				r, got := getAnimal(t, x["id"])
				t.Equal(r, "the owner shown on the animal", obj{"name": "Shown", "phones": []any{a, b}}, ownerOf(t, got))
			}
			t.Status(t.Do("PUT", ownerPath(o["id"]), obj{"name": "Shown", "phones": []any{c, a}}), 200)
			for _, x := range []obj{d, k} {
				r, got := getAnimal(t, x["id"])
				t.Equal(r, "the owner shown after the change", obj{"name": "Shown", "phones": []any{c, a}}, ownerOf(t, got))
			}
		}),
		phoneTest("inline-matches-any", "An inline owner with one known number among new ones is that owner, who is not changed", inlineRule, func(t *suite.T) {
			a, b, fresh := phone(), phone(), phone()
			o := ownerWith(t, "Known", a, b)
			c := createAnimal(t, "cat", obj{"owner": obj{"name": "Someone Else", "phones": []any{fresh, reformat(b)}}})
			t.Equal(nil, "the cat has the known owner", o["id"], ownerID(t, c))
			r, got := getOwner(t, o["id"])
			t.Equal(r, "the owner's name is unchanged", "Known", got["name"])
			t.Equal(r, "the owner's numbers are unchanged", []any{a, b}, got["phones"])
			found, last := ownersByPhone(t, fresh)
			t.Equal(last, "nobody got the inline owner's other number", []string{}, found)
		}),
		phoneTest("inline-ambiguous", "An inline owner whose numbers belong to two owners is 409 owner_ambiguous", inlineRule, func(t *suite.T) {
			a, b := phone(), phone()
			ownerWith(t, "One", a)
			ownerWith(t, "Other", b)
			for _, sp := range []string{"dog", "cat"} {
				t.Error(postAnimal(t, animalInput(sp, obj{"owner": obj{"name": "Both", "phones": []any{a, b}}})), 409, "owner_ambiguous")
			}
		}),
		phoneTest("inline-new", "An inline owner with unknown numbers becomes a new owner with those numbers, in order", inlineRule, func(t *suite.T) {
			a, b := phone(), phone()
			d := createAnimal(t, "dog", obj{"owner": obj{"name": "Brand New", "phones": []any{a, b}}})
			r, got := getOwner(t, ownerID(t, d))
			t.Equal(r, "the new owner's name", "Brand New", got["name"])
			t.Equal(r, "the new owner's numbers", []any{a, b}, got["phones"])
		}),
		phoneTest("inline-rejects", "An inline owner with a phone field, or with a number twice, is 400 validation_failed", phonesRule, func(t *suite.T) {
			a := phone()
			in := wire(t, animalInput("cat", nil))
			in["owner"] = obj{"name": "Old Shape", "phone": a}
			t.Error(t.Do("POST", animalsPath(t, "cat"), in), 400, "validation_failed")
			t.Error(postAnimal(t, animalInput("cat", obj{"owner": obj{"name": "Twice", "phones": []any{a, reformat(a)}}})), 400, "validation_failed")
		}),
		phoneTest("import", "An import matches inline owners by any number, and rejects an ambiguous line with owner_ambiguous", inlineRule+" "+importRule, func(t *suite.T) {
			a, b, c := phone(), phone(), phone()
			o := ownerWith(t, "Importer", a, b)
			ownerWith(t, "Bystander", c)
			good := animalInput("cat", obj{"owner": obj{"name": "Whoever", "phones": []any{reformat(b)}}})
			r, res := importLines(t, "cat",
				line(t, good),
				line(t, animalInput("cat", obj{"owner": obj{"name": "Both", "phones": []any{a, c}}})),
			)
			t.Equal(r, "one line imported", 1, res["imported"])
			errs, _ := res["errors"].([]any)
			t.Require(r, "one line rejected", len(errs) == 1, "1", show(len(errs)))
			t.Equal(r, "the rejected line", 2, field(errs[0], "line"))
			t.Equal(r, "its code", "owner_ambiguous", field(errs[0], "code"))
			items, last := listAll(t, ownerAnimalsPath(t, o["id"], "cat"), nil)
			names := []any{}
			for _, it := range items {
				names = append(names, it["name"])
			}
			t.Equal(last, "the imported cat is the known owner's", []any{good["name"]}, names)
		}),
		suite.Test{
			ID: "v2/phones/audit", Since: sincePhones,
			Title: "An owner's audit entries show phones",
			Rule:  auditRule + " Audit entries made from 2.3.0 on show owners with `phones`.",
			Run: func(t *suite.T) {
				a, b := phone(), phone()
				o := ownerWith(t, "Audited", a)
				t.Status(t.Do("PUT", ownerPath(o["id"]), obj{"name": "Audited", "phones": []any{a, b}}), 200)
				es, last := audit(t, "owner", o["id"])
				t.Require(last, "a create and an update entry", len(es) == 2, "2", show(len(es)))
				t.Equal(last, "create: after has the one number", []any{a}, field(es[0]["after"], "phones"))
				t.Equal(last, "update: before has the one number", []any{a}, field(es[1]["before"], "phones"))
				t.Equal(last, "update: after has both", []any{a, b}, field(es[1]["after"], "phones"))
			},
		},

		// ---- /v1 ---------------------------------------------------------------
		suite.Test{
			ID: "v2/phones/v1-primary", Since: sincePhones, Until: "3.0.0",
			Title: "In /v1 an owner's phone is their primary number, on the owner and on their dogs",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a, b := phone(), phone()
				o := ownerWith(t, "Primary", a, b)
				d := of(t, "dog", o["id"], nil)
				r := t.Do("GET", v1Path("owners", o["id"]), nil)
				t.Status(r, 200)
				t.Equal(r, "the /v1 owner's phone", a, r.Obj(t)["phone"])
				r = t.Do("GET", v1Path("dogs", d["id"]), nil)
				t.Status(r, 200)
				t.Equal(r, "the /v1 dog's owner", obj{"name": "Primary", "phone": a}, r.Obj(t)["owner"])
			},
		},
		suite.Test{
			ID: "v2/phones/v1-lookup-any", Since: sincePhones, Until: "3.0.0",
			Title: "GET /v1/owners?phone finds an owner by their second number",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a, b := phone(), phone()
				o := ownerWith(t, "Second", a, b)
				items, last := listAll(t, "/v1/owners", url.Values{"phone": {reformat(b)}})
				t.Equal(last, "the owner, by their second number", []string{fmt.Sprint(o["id"])}, ids(items))
				if len(items) == 1 {
					t.Equal(last, "shown with their primary number", a, items[0]["phone"])
				}
			},
		},
		suite.Test{
			ID: "v2/phones/v1-taken-any", Since: sincePhones, Until: "3.0.0",
			Title: "POST /v1/owners with a number an owner has in second place is 409 phone_taken",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a, b := phone(), phone()
				ownerWith(t, "Has Two", a, b)
				r := t.Do("POST", "/v1/owners", obj{"name": "Wants One", "phone": b})
				t.Status(r, 409)
				t.Equal(r, "the 1.x error code", "phone_taken", r.Obj(t)["error"])
			},
		},
		suite.Test{
			ID: "v2/phones/v1-post-one", Since: sincePhones, Until: "3.0.0",
			Title: "An owner made through /v1/owners has that one number",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a := phone()
				r := t.Do("POST", "/v1/owners", obj{"name": "From V1", "phone": a})
				t.Status(r, 201)
				r2, got := getOwner(t, r.Obj(t)["id"])
				t.Equal(r2, "phones", []any{a}, got["phones"])
			},
		},
		suite.Test{
			ID: "v2/phones/v1-put", Since: sincePhones, Until: "3.0.0",
			Title: "PUT /v1/owners replaces the primary number and keeps the rest of the list",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a, b, c, n := phone(), phone(), phone(), phone()
				o := ownerWith(t, "Keeps Rest", a, b, c)
				t.Status(t.Do("PUT", v1Path("owners", o["id"]), obj{"name": "Keeps Rest", "phone": n}), 200)
				r, got := getOwner(t, o["id"])
				t.Equal(r, "the new primary number, then the rest", []any{n, b, c}, got["phones"])
				found, last := ownersByPhone(t, a)
				t.Equal(last, "nobody has the replaced number", []string{}, found)
				again := reformat(c)
				t.Status(t.Do("PUT", v1Path("owners", o["id"]), obj{"name": "Keeps Rest", "phone": again}), 200)
				r, got = getOwner(t, o["id"])
				t.Equal(r, "a number already in the list moves to the front, as now written", []any{again, b}, got["phones"])
			},
		},
		suite.Test{
			ID: "v2/phones/v1-inline", Since: sincePhones, Until: "3.0.0",
			Title: "A dog registered through /v1 with an owner's second number gets that owner",
			Rule:  v1PhoneRule,
			Run: func(t *suite.T) {
				a, b := phone(), phone()
				o := ownerWith(t, "Second Line", a, b)
				r := t.Do("POST", "/v1/dogs", obj{"name": uniq("Old"), "breed": "Beagle", "sex": "male", "neutered": true,
					"owner": obj{"name": "Whoever", "phone": reformat(b)}})
				t.Status(r, 201)
				t.Equal(r, "the dog's owner", o["id"], r.Obj(t)["owner_id"])
				r2, got := getOwner(t, o["id"])
				t.Equal(r2, "the owner's numbers are unchanged", []any{a, b}, got["phones"])
			},
		},
	)
	suite.AddMigration(suite.Migration{
		To: sincePhones, ID: "upgrade/2.3.0/phone-becomes-phones",
		Title: "Owners from 2.2.0 have their one phone number as their phones; old audit entries keep phone",
		Rule:  phonesUp,
		Before: func(t *suite.T) map[string]string {
			ph := phone()
			o := createOwner(t, "Before Phones", ph)
			c := of(t, "cat", o["id"], nil)
			return map[string]string{"owner": fmt.Sprint(o["id"]), "phone": ph, "cat": fmt.Sprint(c["id"])}
		},
		After: func(t *suite.T, s map[string]string) {
			know(s["cat"], "cat")
			r, o := getOwner(t, s["owner"])
			t.Equal(r, "the owner's phones", []any{s["phone"]}, o["phones"])
			_, old := o["phone"]
			t.True(r, "there is no `phone` field", !old, "no phone", show(o["phone"]))
			r, c := getAnimal(t, s["cat"])
			t.Equal(r, "the owner shown on their cat", obj{"name": "Before Phones", "phones": []any{s["phone"]}}, ownerOf(t, c))
			found, last := ownersByPhone(t, reformat(s["phone"]))
			t.Equal(last, "the owner is found by the number", []string{s["owner"]}, found)
			es, last := audit(t, "owner", s["owner"])
			t.Require(last, "the owner's create entry from 2.2.0 is still there", len(es) >= 1, "at least 1", show(len(es)))
			t.Equal(last, "the old entry still shows `phone`", s["phone"], field(es[0]["after"], "phone"))
		},
	})
}
