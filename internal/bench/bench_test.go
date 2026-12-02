package bench

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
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
	var n, imported atomic.Int64
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case broken && r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/rooms/"):
			w.WriteHeader(500)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/import"):
			b, _ := io.ReadAll(r.Body)
			lines := int64(strings.Count(strings.TrimSpace(string(b)), "\n") + 1)
			imported.Add(lines)
			fmt.Fprintf(w, `{"imported":%d,"rejected":0,"errors":[]}`, lines)
		case r.URL.Path == "/locations":
			fmt.Fprint(w, `[{"id":"main"}]`)
		case r.URL.Path == "/owners":
			// Owner i has the phone ending in i: its id is o<i>.
			ph := strings.Fields(r.URL.Query().Get("phone"))
			o, _ := strconv.Atoi(ph[len(ph)-1])
			fmt.Fprintf(w, `{"items":[{"id":"o%d"}],"next_cursor":null}`, o)
		case strings.HasPrefix(r.URL.Path, "/owners/o"):
			// Its imported animals, two a page: "Bench i" has id a<i>.
			o, _ := strconv.Atoi(strings.Split(strings.TrimPrefix(r.URL.Path, "/owners/o"), "/")[0])
			from, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
			end := min((o+1)*perOwner, int(imported.Load()))
			from = max(from, o*perOwner)
			to := min(from+2, end)
			var items []string
			for i := from; i < to; i++ {
				items = append(items, fmt.Sprintf(`{"id":"a%d","name":"Bench %d"}`, i, i))
			}
			next := "null"
			if to < end {
				next = fmt.Sprintf(`"%d"`, to)
			}
			fmt.Fprintf(w, `{"items":[%s],"next_cursor":%s}`, strings.Join(items, ","), next)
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
	return Config{Rate: 200, Warmup: 100 * time.Millisecond, Duration: 400 * time.Millisecond, Animals: 400, Timeout: time.Second, SeedTimeout: 5 * time.Second}
}

func TestRunMeasuresEveryScenario(t *testing.T) {
	srv, _ := fake(false)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("3.0.0"), quick(), Plan(suite.MustVersion("3.0.0"), true), nil, nil)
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
	if !slices.Equal(names, []string{Mixed, "lookup", "rooms", "placement", "reservations"}) {
		t.Fatalf("scenarios %v", names)
	}
}

func TestServerErrorsCount(t *testing.T) {
	srv, _ := fake(true)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("1.2.0"), quick(), Plan(suite.MustVersion("1.2.0"), true), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Errors == 0 || rows[2].Scenario != "rooms" || rows[2].Errors == 0 || rows[2].Statuses["500"] != rows[2].Errors {
		t.Fatalf("500s not counted as errors: %+v", rows)
	}
}

func TestNothingBefore110(t *testing.T) {
	srv, n := fake(false)
	defer srv.Close()
	rows, err := Run(context.Background(), srv.URL, suite.MustVersion("1.0.0"), quick(), []string{Mixed}, nil, nil)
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

func TestPlan(t *testing.T) {
	v := suite.MustVersion("2.0.0")
	if p := Plan(v, false); !slices.Equal(p, []string{Mixed}) {
		t.Errorf("most versions run only the mix: %v", p)
	}
	if p := Plan(v, true); !slices.Equal(p, []string{Mixed, "lookup", "rooms"}) {
		t.Errorf("full: %v", p)
	}
	if Plan(suite.MustVersion("1.0.0"), true) != nil {
		t.Error("nothing before 1.1.0")
	}
	if !Introduces(suite.MustVersion("2.1.0")) || Introduces(v) {
		t.Error("placement starts at 2.1.0")
	}
}

func TestSeedOnceMeasureTwice(t *testing.T) {
	srv, n := fake(false)
	defer srv.Close()
	s, err := Seed(context.Background(), srv.URL, suite.MustVersion("1.1.0"), quick(), nil)
	if err != nil {
		t.Fatal(err)
	}
	seeded := n.Load()
	for i := 0; i < 2; i++ {
		rows, err := s.Measure(context.Background(), []string{Mixed}, nil)
		if err != nil || len(rows) != 1 || rows[0].Requests < 60 {
			t.Fatalf("measure %d: %+v %v", i, rows, err)
		}
	}
	if n.Load()-seeded < 120 {
		t.Fatal("measuring doesn't seed again but does send load")
	}
}

func TestImportSeedsAndReportsRun(t *testing.T) {
	srv, _ := fake(false)
	defer srv.Close()
	v := suite.MustVersion("4.1.0")
	rows, err := Run(context.Background(), srv.URL, v, quick(), Plan(v, true), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Scenario)
	}
	if !strings.Contains(strings.Join(names, " "), "reports") {
		t.Errorf("scenarios at 4.1.0 = %v, want reports among them", names)
	}
}

// Loading the data has its own timeout: a request slower than the gate's
// doesn't fail the seed, and a failed seed says how far it got.
func TestSeedHasItsOwnTimeout(t *testing.T) {
	var slow atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Duration(slow.Load()))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		fmt.Fprint(w, `{"id":"x"}`)
	}))
	defer srv.Close()
	cfg := Config{Rate: 50, Animals: 8, Timeout: 5 * time.Millisecond, SeedTimeout: 5 * time.Second}
	slow.Store(int64(20 * time.Millisecond))
	s, err := Seed(context.Background(), srv.URL, suite.MustVersion("1.1.0"), cfg, nil)
	if err != nil {
		t.Fatalf("a seed slower than the gate's timeout failed: %v", err)
	}
	if s.Data.Animals != 8 || s.Data.Owners != 2 || s.Data.Requests == 0 || s.Data.Seconds <= 0 {
		t.Errorf("seed data %+v", s.Data)
	}
	cfg.SeedTimeout = time.Millisecond
	_, err = Seed(context.Background(), srv.URL, suite.MustVersion("1.1.0"), cfg, nil)
	var failed *SeedError
	if !errors.As(err, &failed) || failed.Data.Requests == 0 || !strings.Contains(err.Error(), "no response after") {
		t.Errorf("a seed past its own timeout: %v", err)
	}
}

func TestDescribeMixedListsOnlyWhatExists(t *testing.T) {
	d := Describe(Mixed, suite.MustVersion("1.2.0"))
	if !strings.Contains(d, "rooms") || strings.Contains(d, "reservations:") || strings.Contains(d, "reports:") {
		t.Errorf("mixed at 1.2.0: %s", d)
	}
}
