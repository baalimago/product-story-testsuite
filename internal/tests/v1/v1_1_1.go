package v1

import (
	"fmt"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

const weightRule = "`weight_kg` is body weight in kilograms, greater than 0 and at most 120, rounded to one decimal place (half away from zero) in responses. `null` when unknown."

func init() {
	suite.Add(
		weightRoundTrip("stored", 12.5, 12.5),
		weightRoundTrip("rounds-down", 12.34, 12.3),
		weightRoundTrip("rounds-up", 12.36, 12.4),
		// 7.25 is exact in binary, so this really is a tie. Banker's
		// rounding (round-half-even) gives 7.2, which is wrong here.
		weightRoundTrip("half-away-from-zero", 7.25, 7.3),
		weightRoundTrip("max", 120, 120),
		weightRoundTrip("integer", 30, 30),
		suite.Test{
			ID: "v1/weight/omitted-null", Since: "1.1.1",
			Title: "A dog registered without weight_kg has weight_kg: null",
			Rule:  weightRule,
			Run: func(t *suite.T) {
				r := t.Do("POST", "/dogs", dogInput(nil))
				t.Status(r, 201)
				d := r.Obj(t)
				v, present := d["weight_kg"]
				actual := show(v)
				if !present {
					actual = "(field missing)"
				}
				t.True(r, "weight_kg is present and null when not given", present && v == nil, "null", actual)
			},
		},
		suite.Test{
			ID: "v1/weight/put-clears", Since: "1.1.1",
			Title: "PUT without weight_kg clears it",
			Rule:  "`PUT` replaces all writable fields. Omitted optional fields are cleared.",
			Run: func(t *suite.T) {
				d := createDog(t, obj{"weight_kg": 20})
				r := t.Do("PUT", dogPath(d["id"]), dogInput(nil))
				t.Status(r, 200)
				t.Equal(r, "PUT without weight_kg sets it to null", nil, r.Obj(t)["weight_kg"])
			},
		},
		badWeight("zero", 0),
		badWeight("negative", -3),
		badWeight("too-heavy", 120.1),
		badWeight("string", "12kg"),
	)
}

func weightRoundTrip(slug string, in, want float64) suite.Test {
	return suite.Test{
		ID: "v1/weight/" + slug, Since: "1.1.1",
		Title: fmt.Sprintf("weight_kg %v is returned as %v", in, want),
		Rule:  weightRule,
		Run: func(t *suite.T) {
			d := createDog(t, obj{"weight_kg": in})
			t.Equal(nil, fmt.Sprintf("POST response shows weight_kg %v as %v", in, want), want, d["weight_kg"])
			r, got := getDog(t, d["id"])
			t.Equal(r, fmt.Sprintf("GET shows weight_kg %v as %v", in, want), want, got["weight_kg"])
		},
	}
}

func badWeight(slug string, v any) suite.Test {
	return suite.Test{
		ID: "v1/weight/rejects-" + slug, Since: "1.1.1",
		Title: fmt.Sprintf("weight_kg %v is rejected with 400 validation_failed", show(v)),
		Rule:  weightRule,
		Run: func(t *suite.T) {
			t.Error(t.Do("POST", "/dogs", dogInput(obj{"weight_kg": v})), 400, "validation_failed")
		},
	}
}
