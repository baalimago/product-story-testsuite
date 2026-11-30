package meter

import (
	"sync/atomic"
	"testing"
)

func TestSubscriptionTokenSentAsBearer(t *testing.T) {
	var key atomic.Value
	up := upstream(t, &key)
	defer up.Close()
	m, err := Start("127.0.0.1:0", Config{Upstream: up.URL, KeyHeader: "Authorization", Key: "sub-token"})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	call(t, m.URL(), "/v1/messages", "dummy")
	if got := key.Load().(string); got != "|Bearer sub-token" {
		t.Fatalf("upstream saw %q, want only the bearer token", got)
	}
}
