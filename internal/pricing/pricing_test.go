package pricing

import "testing"

func TestLookup(t *testing.T) {
	for model, want := range map[string]float64{
		"claude-opus-5-5":                       4,
		"claude-opus-5-5-20261001":              4,
		"claude-opus-5":                         5,
		"anthropic/claude-sonnet-5-5":           2,
		"openrouter/anthropic/claude-haiku-5-5": 0.10,
	} {
		p, ok := Lookup(model)
		if !ok || p.Input != want {
			t.Errorf("%s: %+v %v, want input %v", model, p, ok, want)
		}
	}
	if f := Frontier("https://api.deepseek.com/anthropic"); len(f) != 1 || f[0] != "deepseek-v4-pro" {
		t.Errorf("frontier of deepseek: %v", f)
	}
	if f := Frontier("https://example.com"); f != nil {
		t.Errorf("frontier of an unknown host: %v", f)
	}
	if c := (Price{Input: 2, Output: 10}).Estimate(0, 0, 1e6, 0); c != 2 {
		t.Errorf("estimate %v", c)
	}
	if _, ok := Lookup("no-such-model"); ok {
		t.Error("priced an unknown model")
	}
	if c := (Price{Input: 2, Output: 10, CacheRead: 0.1}).Cost(1e6, 1e5, 0, 1e7); c != 2+1+1 {
		t.Errorf("cost %v", c)
	}
}
