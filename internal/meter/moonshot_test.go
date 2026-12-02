package meter

import "testing"

// Moonshot's Chat Completions usage puts the cache hits in a top-level
// cached_tokens, included in prompt_tokens like OpenAI's.
func TestCountsMoonshotCachedTokens(t *testing.T) {
	var c usageCounter
	got := c.observe([]byte(`{"model":"kimi-k3.1-pro","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":50,"total_tokens":1050,"cached_tokens":400}}`))
	if want := (Tokens{Input: 600, Output: 50, CacheRead: 400}); got != want || c.model != "kimi-k3.1-pro" {
		t.Fatalf("got %+v from %s, want %+v", got, c.model, want)
	}
	// Both shapes at once count the hits once.
	var d usageCounter
	got = d.observe([]byte(`{"usage":{"prompt_tokens":100,"completion_tokens":5,"cached_tokens":40,"prompt_tokens_details":{"cached_tokens":40}}}`))
	if want := (Tokens{Input: 60, Output: 5, CacheRead: 40}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
