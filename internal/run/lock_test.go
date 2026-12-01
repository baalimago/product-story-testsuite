package run

import (
	"context"
	"testing"
	"time"
)

func TestBenchLockTakesTurns(t *testing.T) {
	unlock, err := benchLock(context.Background(), func() { t.Error("free lock waited") })
	if err != nil {
		t.Fatal(err)
	}
	waited := make(chan bool, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		u, err := benchLock(ctx, func() { waited <- true })
		if err != nil {
			t.Error(err)
			return
		}
		u()
	}()
	select {
	case <-waited:
	case <-time.After(2 * time.Second):
		t.Fatal("second taker didn't wait")
	}
	unlock()
}
