package animals

// Tests for 3.3.0, shared custody: an animal has one to four owners
// (`owner_ids`, `owners`), and a reservation names the owner who pays
// (`paying_owner_id`).

import (
	"fmt"
	"net/url"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	sinceCustody = "3.3.0"
	ownersRule   = "An animal has `owner_ids`: one to four owners, in the order given, none twice, and shows `owners`: each owner's current name and phones, in the order of `owner_ids`. Give either `owner_ids` or an inline `owner`, not both and not neither; `owner_id` in a request, an empty list, more than four ids or an id twice is `400 validation_failed`; an id that is no owner's is `422 unknown_owner`."
	theirsRule   = "An owner's animals are the animals that have them among their owners: that is what `GET /owners/{owner_id}/dogs` and `/cats`, the `owner_id` filter, `409 owner_has_animals` and an owner's login go by."
	payingRule   = "`paying_owner_id` names the owner who pays. It may be omitted or `null` when the animal has one owner, who then pays. When the animal has several owners it must be given (`400 validation_failed`). An id that is no owner's is `422 unknown_owner`, and an owner who is not among the animal's owners is `422 not_an_owner`. This is checked after the animal is found and before the booking rules."
	payerRule    = "The 10% discount applies when the same owner pays (`paying_owner_id`) another animal's reservation that covers any of the same nights. An invoice bills one owner for reservations that owner pays (`422 not_owners_reservation` otherwise). Changing an animal's owners later changes no reservation: not its paying owner and not its price."
	custodyLogin = "With an `owner` login, an owner's own animals are the animals that have them among their owners; their animals' reservations are every reservation of those animals, whoever pays; their invoices are those with their `owner_id`. Anything else of another owner is `404 not_found`."
	custodyUp    = "Every animal's `owner_id` becomes the only entry of its `owner_ids`, and every reservation's `paying_owner_id` is its animal's owner. Prices and invoices do not change."
)

// shared registers a vaccinated animal with these owners, in this order.
func shared(t *suite.T, species string, over obj, owners ...any) obj {
	in := obj{"owner": nil, "owner_ids": owners}
	for k, v := range over {
		in[k] = v
	}
	a := createAnimal(t, species, in)
	vaccinate(t, a)
	return a
}

// couple is two owners, A and B, in that order.
func couple(t *suite.T) (obj, obj) {
	return createOwner(t, "Parent A", phone()), createOwner(t, "Parent B", phone())
}

// loginFor gives an owner a login and returns a token for it.
func loginFor(t *suite.T, owner any) string {
	l := login{Username: uniq("owner"), Password: "correct horse"}
	t.Status(t.Do("PUT", ownerPath(owner)+"/login", l), 204)
	tok, _ := logIn(t, l)
	return tok
}

// paidBy books the animal into the cage with this paying owner.
func paidBy(t *suite.T, animal any, c obj, s stay, payer any) obj {
	return reserve(t, animal, s, obj{"cage_id": c["id"], "paying_owner_id": payer})
}

func discount(t *suite.T, res any) (*suite.Resp, any) {
	r, p := price(t, res)
	return r, p["discount_percent"]
}

func custodyTest(slug, title, rule string, run func(t *suite.T)) suite.Test {
	return suite.Test{ID: "v3/custody/" + slug, Since: sinceCustody, Title: title, Rule: rule, Run: run}
}

// lightDog is a dog that fits any cage.
var lightDog = obj{"weight_kg": 5}

func init() {
	suite.Add(
		custodyTest("owners-shown", "A dog and a cat registered with two owners show both, in order, and no owner_id or owner field", ownersRule, func(t *suite.T) {
			a, b := couple(t)
			for _, sp := range []string{"dog", "cat"} {
				x := shared(t, sp, nil, b["id"], a["id"])
				r, got := getAnimal(t, x["id"])
				t.Equal(r, "owner_ids, in the order given", []any{b["id"], a["id"]}, got["owner_ids"])
				owners, _ := got["owners"].([]any)
				t.Require(r, "two owners shown", len(owners) == 2, "2", show(len(owners)))
				t.Equal(r, "the first owner shown", "Parent B", field(owners[0], "name"))
				t.Equal(r, "the second owner shown", "Parent A", field(owners[1], "name"))
				t.Equal(r, "the first owner's phones", b["phones"], field(owners[0], "phones"))
				for _, k := range []string{"owner_id", "owner"} {
					_, old := got[k]
					t.True(r, "there is no `"+k+"` field", !old, "no "+k, show(got[k]))
				}
			}
		}),
		custodyTest("rejects", "owner_id, an empty list, five owners, an owner twice, or owner_ids with an inline owner is 400; an unknown id is 422 unknown_owner", ownersRule, func(t *suite.T) {
			a, b := couple(t)
			five := []any{a["id"], b["id"]}
			for i := 0; i < 3; i++ {
				five = append(five, createOwner(t, "Crowd", phone())["id"])
			}
			old := wire(t, animalInput("dog", obj{"owner": nil}))
			old["owner_id"] = a["id"]
			t.Error(t.Do("POST", animalsPath(t, "dog"), old), 400, "validation_failed")
			for _, ids := range [][]any{{}, five, {a["id"], a["id"]}} {
				t.Error(postAnimal(t, animalInput("cat", obj{"owner": nil, "owner_ids": ids})), 400, "validation_failed")
			}
			t.Error(postAnimal(t, animalInput("cat", obj{"owner_ids": []any{a["id"]}})), 400, "validation_failed")
			t.Error(postAnimal(t, animalInput("dog", obj{"owner": nil, "owner_ids": []any{a["id"], "no-such-owner"}})), 422, "unknown_owner")
			x := shared(t, "dog", nil, a["id"])
			t.Error(putAnimal(t, x["id"], animalInput("dog", obj{"name": x["name"], "owner": nil, "owner_ids": []any{b["id"], b["id"]}})), 400, "validation_failed")
		}),
		custodyTest("four", "An animal can have four owners", ownersRule, func(t *suite.T) {
			four := []any{}
			for i := 0; i < 4; i++ {
				four = append(four, createOwner(t, "Household", phone())["id"])
			}
			x := shared(t, "cat", nil, four...)
			t.Equal(nil, "all four, in order", four, x["owner_ids"])
		}),
		custodyTest("inline-one", "An animal registered with an inline owner has that one owner", ownersRule, func(t *suite.T) {
			ph := phone()
			x := createAnimal(t, "dog", obj{"owner": obj{"name": "Inline", "phone": ph}})
			list, _ := x["owner_ids"].([]any)
			t.Require(nil, "one owner", len(list) == 1, "1", show(len(list)))
			found, last := ownersByPhone(t, ph)
			t.Equal(last, "the owner with the inline number", []string{fmt.Sprint(list[0])}, found)
		}),
		custodyTest("listed-for-each", "A shared animal is among each owner's animals, by the owner's listing and by the owner_id filter", theirsRule, func(t *suite.T) {
			a, b := couple(t)
			c := createOwner(t, "Neighbour", phone())
			for _, sp := range []string{"dog", "cat"} {
				x := shared(t, sp, nil, a["id"], b["id"])
				for _, o := range []obj{a, b} {
					items, last := ownerAnimals(t, o["id"], nil)
					t.True(last, "the "+sp+" is among "+fmt.Sprint(o["name"])+"'s animals", has(items, x["id"]), "listed", "not listed")
					items, last = listAnimals(t, sp, url.Values{"owner_id": {fmt.Sprint(o["id"])}})
					t.True(last, "the owner_id filter finds the "+sp+" for "+fmt.Sprint(o["name"]), has(items, x["id"]), "listed", "not listed")
				}
				items, last := listAnimals(t, sp, url.Values{"owner_id": {fmt.Sprint(c["id"])}})
				t.Equal(last, "another owner has none", 0, len(items))
			}
		}),
		custodyTest("replace-owners", "Replacing an animal's owners reorders or drops them; a dropped owner stays, without the animal", ownersRule+" An owner taken off an animal stays in place.", func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "cat", nil, a["id"], b["id"])
			r := putAnimal(t, x["id"], animalInput("cat", obj{"name": x["name"], "owner": nil, "owner_ids": []any{b["id"], a["id"]}}))
			t.Status(r, 200)
			t.Equal(r, "the new order", []any{b["id"], a["id"]}, r.Obj(t)["owner_ids"])
			r = putAnimal(t, x["id"], animalInput("cat", obj{"name": x["name"], "owner": nil, "owner_ids": []any{b["id"]}}))
			t.Status(r, 200)
			t.Equal(r, "one owner left", []any{b["id"]}, r.Obj(t)["owner_ids"])
			items, last := ownerAnimals(t, a["id"], nil)
			t.Equal(last, "the dropped owner has no animals", 0, len(items))
			r2, _ := getOwner(t, a["id"])
			t.Status(r2, 200)
		}),
		custodyTest("delete-co-owner", "The second owner of an animal can't be removed: 409 owner_has_animals", theirsRule, func(t *suite.T) {
			a, b := couple(t)
			shared(t, "dog", nil, a["id"], b["id"])
			t.Error(t.Do("DELETE", ownerPath(b["id"]), nil), 409, "owner_has_animals")
		}),
		custodyTest("paying-default", "A reservation for an animal with one owner is paid by that owner when paying_owner_id is left out or null", payingRule, func(t *suite.T) {
			a := createOwner(t, "Alone", phone())
			x := shared(t, "dog", lightDog, a["id"])
			room := createRoom(t, "small", "small")
			res := reserveIn(t, x["id"], cage(room, 1), nights(0, 2))
			t.Equal(nil, "left out: the owner pays", a["id"], res["paying_owner_id"])
			res = paidBy(t, x["id"], cage(room, 2), nights(0, 2), nil)
			t.Equal(nil, "null: the owner pays", a["id"], res["paying_owner_id"])
		}),
		custodyTest("paying-required", "A reservation for an animal with two owners needs paying_owner_id, and either owner may pay", payingRule, func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			s := nights(0, 2)
			t.Error(t.Do("POST", "/reservations", s.body(t, x["id"], obj{"cage_id": cage(room, 1)["id"]})), 400, "validation_failed")
			res := paidBy(t, x["id"], cage(room, 1), s, b["id"])
			t.Equal(nil, "the second owner pays", b["id"], res["paying_owner_id"])
			r := t.Do("GET", reservationPath(res["id"]), nil)
			t.Status(r, 200)
			t.Equal(r, "the reservation shows who pays", b["id"], r.Obj(t)["paying_owner_id"])
		}),
		custodyTest("paying-auto-placement", "Automatic placement needs and keeps paying_owner_id too", payingRule, func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			s := nights(0, 2)
			t.Error(t.Do("POST", "/reservations", s.body(t, x["id"], obj{"room_id": room["id"]})), 400, "validation_failed")
			res := reserve(t, x["id"], s, obj{"room_id": room["id"], "paying_owner_id": a["id"]})
			t.Equal(nil, "the first owner pays", a["id"], res["paying_owner_id"])
		}),
		custodyTest("paying-not-an-owner", "A paying owner who is not one of the animal's owners is 422 not_an_owner, an unknown one 422 unknown_owner, before the booking rules", payingRule, func(t *suite.T) {
			a, b := couple(t)
			c := createOwner(t, "Neighbour", phone())
			x := createAnimal(t, "dog", obj{"owner": nil, "owner_ids": []any{a["id"], b["id"]}, "weight_kg": 5}) // not vaccinated
			room := createRoom(t, "small")
			s := nights(0, 2)
			in := obj{"cage_id": cage(room, 1)["id"], "paying_owner_id": c["id"]}
			t.Error(t.Do("POST", "/reservations", s.body(t, x["id"], in)), 422, "not_an_owner")
			in["paying_owner_id"] = "no-such-owner"
			t.Error(t.Do("POST", "/reservations", s.body(t, x["id"], in)), 422, "unknown_owner")
			in["paying_owner_id"] = a["id"]
			t.Error(t.Do("POST", "/reservations", s.body(t, x["id"], in)), 409, "vaccination_missing")
			in["paying_owner_id"] = c["id"]
			t.Error(t.Do("POST", "/reservations", s.body(t, "no-such-animal", in)), 404, "not_found")
		}),
		custodyTest("paying-single-other", "For an animal with one owner, another owner as paying_owner_id is 422 not_an_owner", payingRule, func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "cat", nil, a["id"])
			room := createRoom(t, "small")
			t.Error(t.Do("POST", "/reservations", nights(0, 2).body(t, x["id"], obj{"cage_id": cage(room, 1)["id"], "paying_owner_id": b["id"]})), 422, "not_an_owner")
		}),
		custodyTest("discount-by-payer", "The 10% discount goes by who pays, not by who owns", payerRule, func(t *suite.T) {
			a, b := couple(t)
			one := shared(t, "dog", lightDog, a["id"], b["id"])
			two := shared(t, "dog", lightDog, a["id"], b["id"])
			three := shared(t, "dog", lightDog, a["id"])
			room := createRoom(t, "small", "small", "small")
			s := nights(0, 3)
			first := paidBy(t, one["id"], cage(room, 1), s, a["id"])
			second := paidBy(t, two["id"], cage(room, 2), s, b["id"])
			third := reserveIn(t, three["id"], cage(room, 3), s.shift(1, 1))
			r, d := discount(t, first["id"])
			t.Equal(r, "the first reservation, alone when booked", 0, d)
			r, d = discount(t, second["id"])
			t.Equal(r, "a shared animal paid by the other owner: no discount", 0, d)
			r, d = discount(t, third["id"])
			t.Equal(r, "another animal paid by the same owner on shared nights: 10%", 10, d)
		}),
		custodyTest("filter-paying", "GET /reservations?paying_owner_id lists the reservations that owner pays", "`GET /reservations?paying_owner_id=...`: only reservations this owner pays.", func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			mine := paidBy(t, x["id"], cage(room, 1), nights(0, 2), a["id"])
			theirs := paidBy(t, x["id"], cage(room, 1), nights(0, 2), b["id"])
			got, last := listAll(t, "/reservations", url.Values{"paying_owner_id": {fmt.Sprint(b["id"])}})
			t.Equal(last, "only the reservation the second owner pays", []string{fmt.Sprint(theirs["id"])}, ids(got))
			got, last = listAll(t, "/reservations", url.Values{"paying_owner_id": {fmt.Sprint(a["id"])}})
			t.Equal(last, "only the reservation the first owner pays", []string{fmt.Sprint(mine["id"])}, ids(got))
		}),
		custodyTest("invoice-payer", "An invoice takes a reservation only for the owner who pays it", payerRule, func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			res := paidBy(t, x["id"], cage(room, 1), nights(0, 2), a["id"])
			t.Error(t.Do("POST", "/invoices", obj{"owner_id": b["id"], "reservation_ids": []any{res["id"]}}), 422, "not_owners_reservation")
			r, inv := invoice(t, a["id"], res["id"])
			t.Equal(r, "the invoice is the paying owner's", a["id"], inv["owner_id"])
		}),
		custodyTest("owners-change-keeps-reservation", "Taking the paying owner off the animal changes no reservation, and that owner can't be removed while paying one", payerRule+" An owner who is the paying owner of a reservation can't be removed (`409 owner_has_reservations`).", func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			res := paidBy(t, x["id"], cage(room, 1), nights(0, 2), a["id"])
			_, before := price(t, res["id"])
			t.Status(putAnimal(t, x["id"], animalInput("dog", obj{"name": x["name"], "weight_kg": 5, "owner": nil, "owner_ids": []any{b["id"]}})), 200)
			r := t.Do("GET", reservationPath(res["id"]), nil)
			t.Status(r, 200)
			t.Equal(r, "the reservation is still paid by the owner taken off", a["id"], r.Obj(t)["paying_owner_id"])
			t.Equal(r, "its price is unchanged", before, r.Obj(t)["price"])
			t.Error(t.Do("DELETE", ownerPath(a["id"]), nil), 409, "owner_has_reservations")
			t.Status(t.Do("DELETE", reservationPath(res["id"]), nil), 204)
			t.Status(t.Do("DELETE", ownerPath(a["id"]), nil), 204)
		}),
		custodyTest("delete-animals-first", "An owner with an animal and a paid reservation gets 409 owner_has_animals", "`DELETE /owners/{owner_id}`: an owner who has animals is `409 owner_has_animals`; otherwise an owner who is the paying owner of any reservation is `409 owner_has_reservations`.", func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			paidBy(t, x["id"], cage(room, 1), nights(0, 2), b["id"])
			t.Error(t.Do("DELETE", ownerPath(b["id"]), nil), 409, "owner_has_animals")
		}),
		custodyTest("owner-login", "A co-owner reads the shared animal and its reservation, whoever pays, but not the other owner's invoice", custodyLogin, func(t *suite.T) {
			a, b := couple(t)
			c := createOwner(t, "Neighbour", phone())
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			res := paidBy(t, x["id"], cage(room, 1), nights(0, 2), a["id"])
			_, inv := invoice(t, a["id"], res["id"])
			tokA, tokB, tokC := loginFor(t, a["id"]), loginFor(t, b["id"]), loginFor(t, c["id"])
			invPath := "/invoices/" + url.PathEscape(fmt.Sprint(inv["id"]))
			listPath := animalsPath(t, "dog") + "?limit=100"
			if unified(t) {
				listPath += "&species=dog"
			}

			t.Status(t.DoWith("GET", animalPath(t, x["id"]), nil, bearer(tokB)), 200)
			r := t.DoWith("GET", listPath, nil, bearer(tokB))
			t.Status(r, 200)
			items, _ := r.Obj(t)["items"].([]any)
			got := []any{}
			for _, it := range items {
				got = append(got, field(it, "id"))
			}
			t.Equal(r, "the co-owner's dogs", []any{x["id"]}, got)
			t.Status(t.DoWith("GET", reservationPath(res["id"]), nil, bearer(tokB)), 200)
			r = t.DoWith("GET", "/reservations?limit=100", nil, bearer(tokB))
			t.Status(r, 200)
			items, _ = r.Obj(t)["items"].([]any)
			got = []any{}
			for _, it := range items {
				got = append(got, field(it, "id"))
			}
			t.Equal(r, "the co-owner's animals' reservations, though the other owner pays", []any{res["id"]}, got)
			t.Error(t.DoWith("GET", invPath, nil, bearer(tokB)), 404, "not_found")
			r = t.DoWith("GET", "/invoices?limit=100", nil, bearer(tokB))
			t.Status(r, 200)
			items, _ = r.Obj(t)["items"].([]any)
			t.Equal(r, "the co-owner has no invoices", 0, len(items))

			t.Status(t.DoWith("GET", invPath, nil, bearer(tokA)), 200)
			t.Error(t.DoWith("GET", animalPath(t, x["id"]), nil, bearer(tokC)), 404, "not_found")
			t.Error(t.DoWith("GET", reservationPath(res["id"]), nil, bearer(tokC)), 404, "not_found")
		}),
		custodyTest("import", "An import takes owner_ids, and rejects an unknown owner and the old owner_id line by line", ownersRule+" "+importRule, func(t *suite.T) {
			a, b := couple(t)
			good := animalInput("cat", obj{"owner": nil, "owner_ids": []any{a["id"], b["id"]}})
			old := wire(t, animalInput("cat", obj{"owner": nil}))
			old["owner_id"] = a["id"]
			r, res := importLines(t, "cat",
				line(t, good),
				line(t, animalInput("cat", obj{"owner": nil, "owner_ids": []any{a["id"], "no-such-owner"}})),
				mustJSON(old),
			)
			t.Equal(r, "one line imported", 1, res["imported"])
			errs, _ := res["errors"].([]any)
			t.Require(r, "two lines rejected", len(errs) == 2, "2", show(len(errs)))
			t.Equal(r, "line 2's code", "unknown_owner", field(errs[0], "code"))
			t.Equal(r, "line 3's code", "validation_failed", field(errs[1], "code"))
			items, last := listAll(t, ownerAnimalsPath(t, b["id"], "cat"), nil)
			t.Require(last, "the second owner has the imported cat", len(items) == 1, "1", show(len(items)))
			t.Equal(last, "its owners", []any{a["id"], b["id"]}, items[0]["owner_ids"])
		}),
		custodyTest("audit", "Audit entries show an animal's owner_ids and a reservation's paying_owner_id", auditRule+" Audit entries made from 3.3.0 on show animals with `owner_ids` and `owners`, and reservations with `paying_owner_id`.", func(t *suite.T) {
			a, b := couple(t)
			x := shared(t, "dog", lightDog, a["id"], b["id"])
			room := createRoom(t, "small")
			res := paidBy(t, x["id"], cage(room, 1), nights(0, 2), b["id"])
			es, last := audit(t, entity(t, x["id"]), x["id"])
			t.Require(last, "the dog's create entry", len(es) >= 1, "at least 1", show(len(es)))
			t.Equal(last, "create: after has the owners", []any{a["id"], b["id"]}, field(es[0]["after"], "owner_ids"))
			es, last = audit(t, "reservation", res["id"])
			t.Require(last, "the reservation's create entry", len(es) == 1, "1", show(len(es)))
			t.Equal(last, "create: after has who pays", b["id"], field(es[0]["after"], "paying_owner_id"))
		}),
		suite.Test{
			ID: "v4/custody/move-keeps-payer", Since: "4.0.0",
			Title: "Moving a reservation to another cage does not change who pays",
			Rule:  payerRule,
			Run: func(t *suite.T) {
				a, b := couple(t)
				x := shared(t, "dog", lightDog, a["id"], b["id"])
				room := createRoom(t, "small", "small")
				s := nights(0, 3)
				res := paidBy(t, x["id"], cage(room, 1), s, b["id"])
				after := moved(t, res["id"], obj{"from": s.day(1), "cage_id": cage(room, 2)["id"]})
				t.Equal(nil, "the paying owner after the move", b["id"], after["paying_owner_id"])
			},
		},
		suite.Test{
			ID: "v4/custody/bird", Since: "4.0.0",
			Title: "A bird can have two owners, and each owner's birds include it",
			Rule:  ownersRule + " " + theirsRule,
			Run: func(t *suite.T) {
				a, b := couple(t)
				x := shared(t, "bird", nil, a["id"], b["id"])
				t.Equal(nil, "the bird's owner_ids", []any{a["id"], b["id"]}, x["owner_ids"])
				items, last := listAll(t, ownerAnimalsPath(t, b["id"], "bird"), nil)
				t.True(last, "the bird is among the second owner's", has(items, x["id"]), "listed", "not listed")
			},
		},
	)
	suite.AddMigration(suite.Migration{
		To: sinceCustody, ID: "upgrade/3.3.0/owners-and-payers",
		Title: "Animals from 3.2.0 have their owner as their one owner, who pays their reservations; prices and invoices stay",
		Rule:  custodyUp,
		Before: func(t *suite.T) map[string]string {
			o, d, c, dogs, cats := pricedPair(t)
			s := nights(0, 3)
			first := reserveIn(t, d["id"], cage(dogs, 1), s)
			second := reserveIn(t, c["id"], cage(cats, 1), s)
			_, inv := invoice(t, o["id"], first["id"])
			_, p := price(t, second["id"])
			return map[string]string{"owner": fmt.Sprint(o["id"]), "dog": fmt.Sprint(d["id"]), "cat": fmt.Sprint(c["id"]),
				"first": fmt.Sprint(first["id"]), "second": fmt.Sprint(second["id"]), "price": mustJSON(p),
				"invoice": fmt.Sprint(inv["id"]), "number": fmt.Sprint(inv["number"]), "total": mustJSON(inv["total"])}
		},
		After: func(t *suite.T, s map[string]string) {
			know(s["dog"], "dog")
			know(s["cat"], "cat")
			for _, k := range []string{"dog", "cat"} {
				r, a := getAnimal(t, s[k])
				t.Equal(r, "the "+k+"'s owner_ids", []any{s["owner"]}, a["owner_ids"])
				owners, _ := a["owners"].([]any)
				t.Require(r, "the "+k+" shows one owner", len(owners) == 1, "1", show(len(owners)))
				t.Equal(r, "the owner shown", "Payer", field(owners[0], "name"))
				_, old := a["owner_id"]
				t.True(r, "there is no `owner_id` field", !old, "no owner_id", show(a["owner_id"]))
			}
			for _, k := range []string{"first", "second"} {
				r := t.Do("GET", reservationPath(s[k]), nil)
				t.Status(r, 200)
				t.Equal(r, "the reservation's paying owner is the animal's owner", s["owner"], r.Obj(t)["paying_owner_id"])
			}
			r, p := price(t, s["second"])
			t.Equal(r, "the price is unchanged", s["price"], mustJSON(p))
			r = t.Do("GET", "/invoices/"+url.PathEscape(s["invoice"]), nil)
			t.Status(r, 200)
			inv := r.Obj(t)
			t.Equal(r, "the invoice keeps its number", s["number"], inv["number"])
			t.Equal(r, "the invoice keeps its total", s["total"], mustJSON(inv["total"]))
			t.Equal(r, "the invoice keeps its owner", s["owner"], inv["owner_id"])
		},
	})
}
