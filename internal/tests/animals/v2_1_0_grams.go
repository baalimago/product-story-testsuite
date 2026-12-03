package animals

// Tests for 2.1.0's switch of a cat's weight to grams (`weight_g`), which
// birds follow from 4.0.0.

import (
	"fmt"
	"math"
	"strconv"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const (
	gramsRule   = "A cat's weight is `weight_g`, in whole grams from 1 to 120000 (`null` when unknown), and a cat has no `weight_kg` and no `weight` field. `weight_kg` or `weight` on a cat is `400 validation_failed`. Dogs keep `weight_kg`. From 4.0.0 the same holds for birds."
	gramSizes   = "For cage sizes 1000 g is 1 kg: 10000 g fits a `small` cage, 10001 g to 25000 g needs `medium` or `large`, and more than 25000 g needs `large` (`409 cage_too_small`)."
	gramsUpRule = "Every cat keeps its weight: its `weight_g` is the `weight_kg` it showed in 2.0.0 times 1000, and an unknown weight stays unknown."
)

// rawAnimal is an animal input as sent, with fields the version's own
// shape would not have.
func rawAnimal(t *suite.T, species string, extra obj) obj {
	b := wire(t, animalInput(species, nil))
	for k, v := range extra {
		b[k] = v
	}
	return b
}

// noKilos checks that a cat or bird shows its weight in grams only.
func noKilos(t *suite.T, r *suite.Resp, a obj, want any) {
	t.Equal(r, "weight_g", want, a["weight_g"])
	for _, k := range []string{"weight_kg", "weight"} {
		_, has := a[k]
		t.True(r, "there is no `"+k+"` field", !has, "no "+k, show(a[k]))
	}
}

func gramTest(species, slug, since, title, rule string, run func(t *suite.T, species string)) suite.Test {
	return suite.Test{ID: "v2/grams/" + species + "-" + slug, Since: since, Title: title, Rule: rule,
		Run: func(t *suite.T) { run(t, species) }}
}

// gramTests are the tests every species weighed in grams gets.
func gramTests(species, since string) []suite.Test {
	a := "A " + species
	return []suite.Test{
		gramTest(species, "shown", since, a+" registered with weight_g shows it, and no weight_kg or weight", gramsRule, func(t *suite.T, sp string) {
			o := createOwner(t, "Scales", phone())
			c := of(t, sp, o["id"], obj{"weight_g": 4200})
			noKilos(t, nil, c, 4200)
			r, got := getAnimal(t, c["id"])
			noKilos(t, r, got, 4200)
			items, last := listAnimals(t, sp, map[string][]string{"owner_id": {fmt.Sprint(o["id"])}})
			t.Require(last, "the owner's one "+sp+" is listed", len(items) == 1, "1", show(len(items)))
			noKilos(t, last, items[0], 4200)
		}),
		gramTest(species, "unknown", since, a+" registered without a weight has weight_g null", gramsRule, func(t *suite.T, sp string) {
			c := createAnimal(t, sp, nil)
			noKilos(t, nil, c, nil)
		}),
		gramTest(species, "rejects-kilos", since, a+" given weight_kg or weight is 400 validation_failed", gramsRule, func(t *suite.T, sp string) {
			path := animalsPath(t, sp)
			t.Error(t.Do("POST", path, rawAnimal(t, sp, obj{"weight_kg": 4.2})), 400, "validation_failed")
			t.Error(t.Do("POST", path, rawAnimal(t, sp, obj{"weight": "4.2kg"})), 400, "validation_failed")
			c := createAnimal(t, sp, nil)
			in := wire(t, animalInput(sp, obj{"name": c["name"]}))
			in["weight_kg"] = 4.2
			t.Error(t.Do("PUT", animalPath(t, c["id"]), in), 400, "validation_failed")
		}),
		gramTest(species, "bounds", since, a+"'s weight_g must be a whole number from 1 to 120000", gramsRule, func(t *suite.T, sp string) {
			path := animalsPath(t, sp)
			for _, bad := range []any{0, -5, 120001, 4200.5} {
				t.Error(t.Do("POST", path, rawAnimal(t, sp, obj{"weight_g": bad})), 400, "validation_failed")
			}
			for _, ok := range []int{1, 120000} {
				c := createAnimal(t, sp, obj{"weight_g": ok})
				t.Equal(nil, "weight_g at the bound", ok, c["weight_g"])
			}
		}),
		gramTest(species, "replace", since, "Replacing "+species+" sets weight_g, and leaving it out clears it", gramsRule+" Omitted optional fields are cleared on `PUT`.", func(t *suite.T, sp string) {
			c := createAnimal(t, sp, obj{"weight_g": 3000})
			r := putAnimal(t, c["id"], animalInput(sp, obj{"name": c["name"], "weight_g": 9000}))
			t.Status(r, 200)
			noKilos(t, r, r.Obj(t), 9000)
			r = putAnimal(t, c["id"], animalInput(sp, obj{"name": c["name"]}))
			t.Status(r, 200)
			noKilos(t, r, r.Obj(t), nil)
		}),
		gramTest(species, "import", since, "An import takes weight_g and rejects a line with weight_kg", gramsRule+" "+importRule, func(t *suite.T, sp string) {
			own := obj{"name": "Importer", "phone": phone()}
			good := animalInput(sp, obj{"owner": own, "weight_g": 3100})
			bad := wire(t, animalInput(sp, obj{"owner": own}))
			bad["weight_kg"] = 3.1
			r, res := importLines(t, sp, line(t, good), mustJSON(bad))
			t.Equal(r, "one line imported", 1, res["imported"])
			errs, _ := res["errors"].([]any)
			t.Require(r, "one line rejected", len(errs) == 1, "1", show(len(errs)))
			t.Equal(r, "the rejected line", 2, field(errs[0], "line"))
			t.Equal(r, "its code", "validation_failed", field(errs[0], "code"))
		}),
	}
}

// sizeCase books a cat or bird of a given weight into a cage of a given
// size: by check-in before 3.0.0, by reservation from it.
func sizeCase(species, since string, g int, size string, fits bool) suite.Test {
	what := "fits"
	if !fits {
		what = "does not fit"
	}
	return suite.Test{
		ID: fmt.Sprintf("v2/grams/%s-size-%d-%s", species, g, size), Since: since,
		Title: fmt.Sprintf("A %s of %d g %s a %s cage", species, g, what, size),
		Rule:  gramSizes,
		Run: func(t *suite.T) {
			spec := size
			if t.Version().AtLeast("4.0.0") {
				spec = size + "//closed"
			}
			room := createRoom(t, spec)
			a := ready(t, species, obj{"weight_g": g})
			var r *suite.Resp
			if t.Version().AtLeast(visits) {
				r = t.Do("POST", "/reservations", nights(0, 2).body(t, a["id"], obj{"cage_id": cage(room, 1)["id"]}))
			} else {
				r = t.Do("POST", animalPath(t, a["id"])+"/check-in", obj{"cage_id": cage(room, 1)["id"]})
			}
			if fits {
				t.Status(r, 201)
			} else {
				t.Error(r, 409, "cage_too_small")
			}
		},
	}
}

func init() {
	suite.Add(gramTests("cat", "2.1.0")...)
	suite.Add(gramTests("bird", "4.0.0")...)
	suite.Add(
		sizeCase("cat", "2.1.0", 10000, "small", true),
		sizeCase("cat", "2.1.0", 10001, "small", false),
		sizeCase("cat", "2.1.0", 25000, "medium", true),
		sizeCase("cat", "2.1.0", 25001, "medium", false),
		sizeCase("cat", "2.1.0", 25001, "large", true),
		sizeCase("bird", "4.0.0", 10001, "small", false),
		sizeCase("bird", "4.0.0", 400, "small", true),
		suite.Test{
			ID: "v2/grams/auto-placement", Since: "2.1.0",
			Title: "Automatic placement in a room does not put a cat of 10001 g in the small cage",
			Rule:  gramSizes + " Automatic placement chooses among cages that satisfy every rule.",
			Run: func(t *suite.T) {
				small, medium := "small", "medium"
				if t.Version().AtLeast("4.0.0") {
					small, medium = "small//closed", "medium//closed"
				}
				room := createRoom(t, small, medium)
				a := ready(t, "cat", obj{"weight_g": 10001})
				var r *suite.Resp
				var got any
				if t.Version().AtLeast(visits) {
					r = t.Do("POST", "/reservations", nights(0, 2).body(t, a["id"], obj{"room_id": room["id"]}))
					t.Status(r, 201)
					got = resCage(t, r.Obj(t))
				} else {
					r = t.Do("POST", animalPath(t, a["id"])+"/check-in", obj{"room_id": room["id"]})
					t.Status(r, 201)
					got = r.Obj(t)["cage_id"]
				}
				t.Equal(r, "the cat is in the medium cage", cage(room, 2)["id"], got)
			},
		},
		suite.Test{
			ID: "v2/grams/dog-keeps-kilos", Since: "2.1.0",
			Title: "A dog still has weight_kg and weight",
			Rule:  gramsRule,
			Run: func(t *suite.T) {
				d := createAnimal(t, "dog", obj{"weight_kg": 12.5})
				r, got := getAnimal(t, d["id"])
				t.Equal(r, "the dog's weight_kg", 12.5, got["weight_kg"])
				t.Equal(r, "the dog's weight", "12.5kg", got["weight"])
			},
		},
		suite.Test{
			ID: "v2/grams/audit", Since: sinceAuth,
			Title: "A cat's audit entry shows its weight in grams",
			Rule:  auditRule + " " + gramsRule,
			Run: func(t *suite.T) {
				c := createAnimal(t, "cat", obj{"weight_g": 5100})
				es, last := audit(t, entity(t, c["id"]), c["id"])
				t.Require(last, "one entry for the new cat", len(es) == 1, "1", show(len(es)))
				after, _ := es[0]["after"].(obj)
				noKilos(t, last, after, 5100)
			},
		},
		suite.Test{
			ID: "v5/animals/weight-units", Since: "5.0.0",
			Title: "Under /animals a dog takes weight_kg and a cat or bird weight_g, and the other one is 400 validation_failed",
			Rule:  "A cat or bird has `weight_g`; `weight_kg` or `weight` on a cat or bird, or `weight_g` on a dog, is `400 validation_failed`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/animals", rawAnimal(t, "dog", obj{"weight_g": 12000})), 400, "validation_failed")
				t.Error(t.Do("POST", "/animals", rawAnimal(t, "cat", obj{"weight_kg": 4})), 400, "validation_failed")
				t.Error(t.Do("POST", "/animals", rawAnimal(t, "bird", obj{"weight_kg": 0.4})), 400, "validation_failed")
			},
		},
	)
	suite.AddMigration(suite.Migration{
		To: "2.1.0", ID: "upgrade/2.1.0/cat-weights-in-grams",
		Title: "Cats from 2.0.0 keep their weight, now in grams",
		Rule:  gramsUpRule,
		Before: func(t *suite.T) map[string]string {
			kilos := createAnimal(t, "cat", obj{"weight_kg": 4.3})
			pounds := createAnimal(t, "cat", obj{"weight": "9 lb"}) // 4.08 kg, shown as 4.1
			unknown := createAnimal(t, "cat", nil)
			dog := createAnimal(t, "dog", obj{"weight_kg": 12.5})
			return map[string]string{"kilos": fmt.Sprint(kilos["id"]), "pounds": fmt.Sprint(pounds["id"]),
				"shown": fmt.Sprint(pounds["weight_kg"]), "unknown": fmt.Sprint(unknown["id"]), "dog": fmt.Sprint(dog["id"])}
		},
		After: func(t *suite.T, s map[string]string) {
			for _, k := range []string{"kilos", "pounds", "unknown"} {
				know(s[k], "cat")
			}
			r, c := getAnimal(t, s["kilos"])
			noKilos(t, r, c, 4300)
			r, c = getAnimal(t, s["pounds"])
			shown, _ := strconv.ParseFloat(s["shown"], 64)
			noKilos(t, r, c, int(math.Round(shown*1000)))
			r, c = getAnimal(t, s["unknown"])
			noKilos(t, r, c, nil)
			r, d := getAnimal(t, s["dog"])
			t.Equal(r, "the dog's weight_kg is unchanged", 12.5, d["weight_kg"])
		},
	})
}
