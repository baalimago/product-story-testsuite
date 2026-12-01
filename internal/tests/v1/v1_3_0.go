package v1

import (
	"fmt"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const weightStringRule = "`weight` is a number followed by `kg`, `lb` or `lbs`, with at most one space between. 1 lb = 0.45359237 kg. Responses always show both fields: `weight_kg` rounded to one decimal and `weight` as that same value followed by `kg` with exactly one decimal and no space."

func init() {
	add(
		weightIn("kg", obj{"weight": "12.5kg"}, 12.5, "12.5kg"),
		weightIn("kg-space", obj{"weight": "12.5 kg"}, 12.5, "12.5kg"),
		weightIn("lb", obj{"weight": "27 lb"}, 12.2, "12.2kg"),
		weightIn("lbs", obj{"weight": "27lbs"}, 12.2, "12.2kg"),
		weightIn("integer", obj{"weight": "12kg"}, 12, "12.0kg"),
		weightIn("from-weight-kg", obj{"weight_kg": 30}, 30, "30.0kg"),
		weightIn("both-agree", obj{"weight_kg": 12.2, "weight": "27 lb"}, 12.2, "12.2kg"),
		// 12.24 and 12.2 both round to 12.2, so they agree.
		weightIn("agree-after-rounding", obj{"weight_kg": 12.24, "weight": "12.2kg"}, 12.2, "12.2kg"),
		suite.Test{
			ID: "v1/weight-string/mismatch-422", Since: "1.3.0",
			Title: "weight_kg and weight that disagree are 422 weight_mismatch",
			Rule:  "When both are given they must agree after converting `weight` to kg and rounding both to one decimal place; otherwise the request fails with `422` and code `weight_mismatch`.",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/dogs", dogInput(obj{"weight_kg": 12.5, "weight": "27 lb"})), 422, "weight_mismatch")
			},
		},
		suite.Test{
			ID: "v1/weight-string/mismatch-after-rounding", Since: "1.3.0",
			Title: "weight_kg 12.25 and weight 12.2kg disagree once both are rounded",
			Rule:  "Both are rounded to one decimal place (half away from zero) before comparing: 12.25 becomes 12.3.",
			Run: func(t *suite.T) {
				t.Error(t.Do("POST", "/dogs", dogInput(obj{"weight_kg": 12.25, "weight": "12.2kg"})), 422, "weight_mismatch")
			},
		},
		suite.Test{
			ID: "v1/weight-string/mismatch-on-put", Since: "1.3.0",
			Title: "PUT with weight_kg and weight that disagree is 422 weight_mismatch and changes nothing",
			Rule:  "Same weight rules on `PUT` as on `POST`.",
			Run: func(t *suite.T) {
				d := createDog(t, obj{"weight_kg": 9})
				t.Error(t.Do("PUT", dogPath(d["id"]), dogInput(obj{"name": d["name"], "weight_kg": 20, "weight": "10kg"})), 422, "weight_mismatch")
				r, got := getDog(t, d["id"])
				t.Equal(r, "a rejected PUT leaves weight_kg as it was", 9, got["weight_kg"])
			},
		},
		suite.Test{
			ID: "v1/weight-string/put-clears-both", Since: "1.3.0",
			Title: "PUT with neither weight field clears the weight",
			Rule:  "When neither is given the weight is cleared (as with any omitted field).",
			Run: func(t *suite.T) {
				d := createDog(t, obj{"weight": "20kg"})
				r := t.Do("PUT", dogPath(d["id"]), dogInput(obj{"name": d["name"]}))
				t.Status(r, 200)
				got := r.Obj(t)
				t.Equal(r, "weight_kg is null after PUT without a weight", nil, got["weight_kg"])
				t.Equal(r, "weight is null after PUT without a weight", nil, got["weight"])
			},
		},
		suite.Test{
			ID: "v1/weight-string/null-when-unknown", Since: "1.3.0",
			Title: "A dog without a weight shows weight: null",
			Rule:  "Responses always include both `weight` and `weight_kg`.",
			Run: func(t *suite.T) {
				d := createDog(t, nil)
				v, present := d["weight"]
				t.True(nil, "weight is present and null when unknown", present && v == nil, "null", show(v))
			},
		},
		badWeightString("unit", "12 stone"),
		badWeightString("two-spaces", "12  kg"),
		badWeightString("no-number", "kg"),
		badWeightString("negative", "-5kg"),
		badWeightString("zero", "0kg"),
		// 300 lb is 136 kg, over the 120 kg limit of weight_kg.
		badWeightString("too-heavy-in-lb", "300 lb"),
	)
}

func weightIn(slug string, in obj, wantKg float64, want string) suite.Test {
	return suite.Test{
		ID: "v1/weight-string/" + slug, Since: "1.3.0",
		Title: fmt.Sprintf("Registering with %s shows weight_kg %v and weight %q", show(in), wantKg, want),
		Rule:  weightStringRule,
		Run: func(t *suite.T) {
			r := t.Do("POST", "/dogs", dogInput(in))
			t.Status(r, 201)
			d := r.Obj(t)
			t.Equal(r, "weight_kg in the response", wantKg, d["weight_kg"])
			t.Equal(r, "weight in the response", want, d["weight"])
			r2, got := getDog(t, d["id"])
			t.Equal(r2, "weight_kg when read back", wantKg, got["weight_kg"])
			t.Equal(r2, "weight when read back", want, got["weight"])
		},
	}
}

func badWeightString(slug, w string) suite.Test {
	return suite.Test{
		ID: "v1/weight-string/rejects-" + slug, Since: "1.3.0",
		Title: fmt.Sprintf("weight %q is 400 validation_failed", w),
		Rule:  weightStringRule + " Converted value must be within the `weight_kg` bounds (greater than 0, at most 120).",
		Run: func(t *suite.T) {
			t.Error(t.Do("POST", "/dogs", dogInput(obj{"weight": w})), 400, "validation_failed")
		},
	}
}
