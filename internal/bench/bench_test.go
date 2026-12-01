package bench

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// fake answers like a kennel that accepts everything; GET /rooms/... fails
// with 500 when broken is set.
func fake(broken bool) (*httptest.Server, *atomic.Int64) {
	var n atomic.Int64
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case broken && r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/rooms/"):
			w.WriteHeader(500)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/check-out"):
			fmt.Fprintf(w, `{"id":"id-%d"}`, id)
		case r.Method == "POST":
			w.WriteHeader(201)
			fmt.Fprintf(w, `{"id":"id-%d"}`, id)
		case r.Method == "DELETE":
			w.WriteHeader(204)
		case r.URL.Path == "/rooms":
			fmt.Fprint(w, `[]`)
		default:
			fmt.Fprintf(w, `{"id":"id-%d","items":[],"next_cursor":"c%d"}`, id, id%5)
		}
	})), &n
}

func quick() Config {
	return Config{Rate: 200, Warmup: 100 * time.Millisecond, Duration: 400 * time.Millisecond, Animals: 400, Timeout: time.Second}
}

func TestRunMeasuresEveryScenario(t *testing.T) {
	srv, _ := fake(false)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("3.0.0"), quick(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Scenario)
		if r.Requests < 60 || r.Errors != 0 || r.P99Ms <= 0 || r.P50Ms > r.P99Ms {
			t.Errorf("%s: implausible result %+v", r.Scenario, r)
		}
	}
	if !slices.Equal(names, []string{"lookup", "rooms", "placement", "reservations"}) {
		t.Fatalf("scenarios %v", names)
	}
}

func TestServerErrorsCount(t *testing.T) {
	srv, _ := fake(true)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("1.2.0"), quick(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1].Scenario != "rooms" || rows[1].Errors == 0 || rows[1].Statuses["500"] != rows[1].Errors {
		t.Fatalf("500s not counted as errors: %+v", rows)
	}
}

func TestNothingBefore110(t *testing.T) {
	srv, n := fake(false)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("1.0.0"), quick(), nil, nil)
	if err != nil || rows != nil || n.Load() != 0 {
		t.Fatalf("1.0.0 has no benchmark, but got %v %v after %d requests", rows, err, n.Load())
	}
}

func TestSlowGate(t *testing.T) {
	cfg := Default()
	fast := results.Bench{Scenario: "lookup", Requests: 1000, Statuses: map[string]int64{"200": 995, "error": 5}}
	if s := Slow([]results.Bench{fast}, nil, cfg); len(s) != 0 {
		t.Fatalf("0.5%% timeouts is under the 1%% gate: %v", s)
	}
	slow := results.Bench{Scenario: "lookup", Requests: 900, Dropped: 100, Statuses: map[string]int64{"200": 880, "error": 20}}
	if s := Slow([]results.Bench{slow}, nil, cfg); len(s) != 1 || !strings.Contains(s[0], "120 of 1000") {
		t.Fatalf("12%% timeouts should fail: %v", s)
	}
	if s := Slow(nil, fmt.Errorf("seeding: POST /reservations: timeout"), cfg); len(s) != 1 {
		t.Fatalf("failed seeding should fail: %v", s)
	}
}
