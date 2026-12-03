// Package bench measures how fast a graded service is. Once a version's
// tests pass, the service gets seeded through its public API and then
// driven at a constant arrival rate. Too many timeouts fail the version
// (see Slow).
//
// Scenarios are cumulative: one introduced at a version runs at every
// later version too, adapted to that version's URLs and shapes, so a later
// change that slows an old hot path shows up. Most versions run only the
// mixed scenario, an even mix of every scenario so far; a full benchmark
// runs each scenario on its own as well (see Plan).
package bench

import (
	"context"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/results"
	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// Config is the load. The same Config must be used for runs that are
// compared; run.json records it.
type Config struct {
	Rate     int           // requests per second, per scenario
	Warmup   time.Duration // load before measuring starts, per scenario
	Duration time.Duration // measured load, per scenario
	Animals  int           // animals seeded before the scenarios
	Timeout  time.Duration // per request; a timeout counts as an error
	// SeedTimeout is how long one request may take while the data is loaded.
	// Loading is not the load test: it only has to finish.
	SeedTimeout time.Duration
	// MaxTimeoutPct is the gate: a scenario in which more than this share
	// of requests time out (or can't even be sent because too many are
	// still waiting) makes the service too slow, and the version fails.
	MaxTimeoutPct float64
	// Header is sent with every request: the login, from 2.2.0.
	Header map[string]string
}

// Default is the load psts grade uses unless told otherwise.
func Default() Config {
	return Config{Rate: 50, Warmup: 3 * time.Second, Duration: 10 * time.Second, Animals: 2000, Timeout: 100 * time.Millisecond, SeedTimeout: 10 * time.Second, MaxTimeoutPct: 1}
}

// Usage reads the service's CPU time and memory in use, for the CPU each
// scenario costs. It may be nil.
type Usage func() (cpu time.Duration, mem int64)

// Mixed is the scenario every benchmarked version runs: an even mix of
// the requests of every scenario that applies.
const Mixed = "mixed"

// Plan lists the scenarios to run at v: the mixed one, and with full every
// scenario that applies on its own too. Nil when nothing is benchmarked
// at v.
func Plan(v suite.Version, full bool) []string {
	as := Applies(v)
	if len(as) == 0 {
		return nil
	}
	if !full {
		return []string{Mixed}
	}
	return append([]string{Mixed}, as...)
}

// Introduces says whether a scenario starts at v.
func Introduces(v suite.Version) bool {
	for _, sc := range scenarios {
		if sc.since == v.String() {
			return true
		}
	}
	return false
}

// Starts lists the scenarios that start at version v ("3.0.0").
func Starts(v string) []string {
	var out []string
	for _, sc := range scenarios {
		if sc.since == v {
			out = append(out, sc.name)
		}
	}
	return out
}

// Applies lists the scenarios (besides the mixed one) that exist at v.
func Applies(v suite.Version) []string {
	var out []string
	for _, sc := range scenarios {
		if v.AtLeast(sc.since) {
			out = append(out, sc.name)
		}
	}
	return out
}

// Progress is what a running benchmark reports for a live display.
type Progress struct {
	Scenario string // "seed" while seeding
	Done     int64  // requests completed in this scenario or seed
	Errors   int64
	Measure  bool // false during warm-up
}

// Run seeds the service at baseURL and runs every scenario for v. Seeding
// failures are returned as errors; request errors during a scenario are
// counted in its result.
func Run(ctx context.Context, baseURL string, v suite.Version, cfg Config, names []string, usage Usage, progress func(Progress)) ([]results.Bench, error) {
	s, err := Seed(ctx, baseURL, v, cfg, progress)
	if s == nil || err != nil {
		return nil, err
	}
	return s.Measure(ctx, names, usage)
}

// Seeded is a service seeded for benchmarking; Measure can run more than
// once on it, to give a slow result a second chance.
type Seeded struct {
	// DB, when set, reads the database's usage, for its CPU per scenario.
	DB Usage
	// Data is what the seed loaded.
	Data     SeedData
	w        *world
	v        suite.Version
	cfg      Config
	progress func(Progress)
}

// Seed fills the service at baseURL with the benchmark data for v. It
// returns nil and no error when nothing is benchmarked at v.
func Seed(ctx context.Context, baseURL string, v suite.Version, cfg Config, progress func(Progress)) (*Seeded, error) {
	if len(Applies(v)) == 0 {
		return nil, nil
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	w := newWorld(baseURL, v, cfg)
	start := time.Now()
	if err := w.seed(ctx, progress); err != nil {
		return nil, &SeedError{Data: w.data(start), Err: err}
	}
	return &Seeded{Data: w.data(start), w: w, v: v, cfg: cfg, progress: progress}, nil
}

// SeedData is what a seed loaded through the API, and how long it took.
type SeedData struct {
	Animals, Owners, Rooms, Reservations int
	Requests                             int64
	Seconds                              float64
	Workers                              int           // requests in flight at once
	Timeout                              time.Duration // per request
}

// SeedError is a seed that didn't finish: Data is how far it got.
type SeedError struct {
	Data SeedData
	Err  error
}

func (e *SeedError) Error() string { return "seeding: " + e.Err.Error() }
func (e *SeedError) Unwrap() error { return e.Err }

// Measure runs the named scenarios (see Plan) for the seeded version, in
// order. Names that don't apply at the version are skipped.
func (s *Seeded) Measure(ctx context.Context, names []string, usage Usage) ([]results.Bench, error) {
	var out []results.Bench
	for _, name := range names {
		sc, seed, ok := s.scenario(name)
		if !ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		// Each scenario gets the same random sequence on every run, so runs
		// in different languages see the same requests.
		rng := rand.New(rand.NewPCG(seed, 0x5eed))
		out = append(out, drive(ctx, s.w, sc, s.cfg, rng, usage, s.DB, s.progress))
	}
	return out, nil
}

// scenario finds a scenario that applies at the seeded version, with its
// random seed.
func (s *Seeded) scenario(name string) (scenario, uint64, bool) {
	var in []scenario
	for i, sc := range scenarios {
		if !s.v.AtLeast(sc.since) {
			continue
		}
		if sc.name == name {
			return sc, uint64(i + 1), true
		}
		in = append(in, sc)
	}
	if name != Mixed || len(in) == 0 {
		return scenario{}, 0, false
	}
	return scenario{name: Mixed, next: func(w *world, rng *rand.Rand) op {
		return in[rng.IntN(len(in))].next(w, rng)
	}}, 0x313, true
}

// Timeouts is how many measured requests got no answer in time (or no
// answer at all) plus how many were dropped because too many were waiting.
func Timeouts(b results.Bench) int64 { return b.Statuses["error"] + b.Dropped }

// Slow lists why a benchmark makes the service too slow: seeding that
// failed, or a scenario with more timeouts than the gate allows. Empty
// means fast enough. Wrong statuses are not counted here; the tests
// judge correctness.
func Slow(rows []results.Bench, err error, cfg Config) []string {
	var out []string
	if err != nil {
		out = append(out, err.Error())
	}
	for _, b := range rows {
		sent := b.Requests + b.Dropped
		if t := Timeouts(b); sent == 0 || 100*float64(t) > cfg.MaxTimeoutPct*float64(sent) {
			out = append(out, fmt.Sprintf("%s: %d of %d requests timed out", b.Scenario, t, sent))
		}
	}
	return out
}

// Describe says what a scenario does at v, for the agent's report.
func Describe(name string, v suite.Version) string {
	if name == Mixed {
		var parts []string
		for _, n := range Applies(v) {
			parts = append(parts, n+": "+Describe(n, v))
		}
		return "an even mix of the requests of every scenario at this version. " + strings.Join(parts, ". ")
	}
	for _, sc := range scenarios {
		if sc.name == name {
			return sc.what
		}
	}
	return ""
}

// ---- driving load -----------------------------------------------------------

// op is one request a scenario wants made.
type op struct {
	method, path string
	body         any
	raw, ctype   string                        // a body that isn't JSON, e.g. an NDJSON import
	ok           []int                         // statuses that are not errors
	after        func(status int, body []byte) // sees the response, e.g. to keep a cursor
}

// maxInFlight caps concurrent requests. A request that would exceed it is
// dropped and counted, rather than queued, so the arrival rate stays fixed.
const maxInFlight = 512

func drive(ctx context.Context, w *world, sc scenario, cfg Config, rng *rand.Rand, usage, db Usage, progress func(Progress)) results.Bench {
	res := results.Bench{Scenario: sc.name, Rate: cfg.Rate, Seconds: cfg.Duration.Seconds(), Statuses: map[string]int64{}}
	interval := time.Second / time.Duration(max(cfg.Rate, 1))
	total := cfg.Warmup + cfg.Duration
	var (
		mu        sync.Mutex
		lat       []time.Duration
		done, bad atomic.Int64
		measuring atomic.Bool
		wg        sync.WaitGroup
		cpu0      time.Duration
		dbCPU0    time.Duration
	)
	sem := make(chan struct{}, maxInFlight)
	start := time.Now()
	stopTick := make(chan struct{})
	go func() {
		t := time.NewTicker(500 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stopTick:
				return
			case <-t.C:
				progress(Progress{Scenario: sc.name, Done: done.Load(), Errors: bad.Load(), Measure: measuring.Load()})
			}
		}
	}()
	for i := 0; ; i++ {
		intended := start.Add(time.Duration(i) * interval)
		elapsed := intended.Sub(start)
		if elapsed >= total {
			break
		}
		if elapsed >= cfg.Warmup && !measuring.Load() {
			measuring.Store(true)
			done.Store(0)
			bad.Store(0)
			if usage != nil {
				cpu0, _ = usage()
			}
			if db != nil {
				dbCPU0, _ = db()
			}
		}
		if d := time.Until(intended); d > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(d):
			}
		}
		if ctx.Err() != nil {
			break
		}
		o := sc.next(w, rng)
		measure := measuring.Load()
		select {
		case sem <- struct{}{}:
		default:
			if measure {
				mu.Lock()
				res.Dropped++
				mu.Unlock()
			}
			continue
		}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			status, body, err := w.do(ctx, o)
			// Latency counts from when the request was due, not when it was
			// sent, so a stalled service can't hide its queue.
			d := time.Since(intended)
			failed := err != nil || !slices.Contains(o.ok, status)
			if err == nil && o.after != nil {
				o.after(status, body)
			}
			done.Add(1)
			if failed {
				bad.Add(1)
			}
			if !measure {
				return
			}
			key := fmt.Sprint(status)
			if err != nil {
				key = "error"
			}
			mu.Lock()
			lat = append(lat, d)
			res.Requests++
			if failed {
				res.Errors++
			}
			res.Statuses[key]++
			mu.Unlock()
		}()
	}
	wg.Wait()
	close(stopTick)
	if usage != nil {
		cpu1, mem := usage()
		res.CPUSeconds, res.MemBytes = (cpu1 - cpu0).Seconds(), mem
	}
	if db != nil {
		dbCPU1, _ := db()
		res.DBCPUSeconds = (dbCPU1 - dbCPU0).Seconds()
	}
	slices.Sort(lat)
	if n := len(lat); n > 0 {
		var sum time.Duration
		for _, d := range lat {
			sum += d
		}
		pct := func(p float64) float64 { return ms(lat[min(n-1, int(p*float64(n)))]) }
		res.P50Ms, res.P90Ms, res.P99Ms, res.MaxMs = pct(0.50), pct(0.90), pct(0.99), ms(lat[n-1])
		res.MeanMs = ms(sum / time.Duration(n))
	}
	if res.Seconds > 0 {
		res.RPS = float64(res.Requests-res.Errors) / res.Seconds
	}
	return res
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// ---- the world the scenarios work on ------------------------------------------

type world struct {
	base   string // service root
	v      suite.Version
	cfg    Config
	client *http.Client
	loader *http.Client // for seeding: the same connections, a longer timeout

	animals  string // the dogs' register: "/dogs", from 5.0.0 "/animals"
	owners   int
	booked   int
	sent     atomic.Int64 // seed requests
	seeded   []*animal
	ready    []*animal // vaccinated: allowed in
	rooms    []string
	churn    []*animal // a pool that is checked in and out (booked and cancelled)
	cursorMu sync.Mutex
	cursors  []string
}

type animal struct {
	id      string
	species string
	busy    atomic.Bool
	in      bool   // checked in (before 3.0.0)
	booking string // its churn reservation (3.0.0)
}

func newWorld(base string, v suite.Version, cfg Config) *world {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConns, tr.MaxIdleConnsPerHost = maxInFlight, maxInFlight
	w := &world{base: strings.TrimRight(base, "/"), v: v, cfg: cfg, client: &http.Client{Transport: tr, Timeout: cfg.Timeout}, loader: &http.Client{Transport: tr, Timeout: cfg.SeedTimeout}, animals: "/dogs"}
	if w.unified() {
		w.animals = "/animals"
	}
	return w
}

func (w *world) data(start time.Time) SeedData {
	n := 0
	for _, a := range w.seeded {
		if a != nil {
			n++
		}
	}
	return SeedData{
		Animals: n, Owners: w.owners, Rooms: len(w.rooms), Reservations: w.booked,
		Requests: w.sent.Load(), Seconds: time.Since(start).Seconds(), Workers: seedWorkers, Timeout: w.cfg.SeedTimeout,
	}
}

func (w *world) do(ctx context.Context, o op) (int, []byte, error) {
	return w.send(ctx, w.client, o)
}

func (w *world) send(ctx context.Context, client *http.Client, o op) (int, []byte, error) {
	var body io.Reader
	if o.body != nil {
		body = strings.NewReader(mustJSON(o.body))
	} else if o.ctype != "" {
		body = strings.NewReader(o.raw)
	}
	req, err := http.NewRequestWithContext(ctx, o.method, w.base+o.path, body)
	if err != nil {
		return 0, nil, err
	}
	if o.body != nil {
		req.Header.Set("Content-Type", "application/json")
	} else if o.ctype != "" {
		req.Header.Set("Content-Type", o.ctype)
	}
	for k, v := range w.cfg.Header {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	return resp.StatusCode, b, err
}

// unified: one register for every species, with a species field.
func (w *world) unified() bool { return w.v.AtLeast("5.0.0") }

// register is where animals of a species are registered and listed.
func (w *world) register(species string) string {
	if w.unified() || species == "dog" {
		return w.animals
	}
	return "/" + species + "s"
}

func (w *world) animalPath(a *animal) string { return w.register(a.species) + "/" + a.id }

// refKey is the field that names an animal in other objects.
func (w *world) refKey(a *animal) string {
	if w.unified() {
		return "animal_id"
	}
	if w.v.AtLeast("2.0.0") {
		return a.species + "_id"
	}
	return "dog_id"
}

func (w *world) keepCursor(c string) {
	w.cursorMu.Lock()
	defer w.cursorMu.Unlock()
	if len(w.cursors) < 200 {
		w.cursors = append(w.cursors, c)
	}
}

func (w *world) cursor(rng *rand.Rand) string {
	w.cursorMu.Lock()
	defer w.cursorMu.Unlock()
	if len(w.cursors) == 0 {
		return ""
	}
	return w.cursors[rng.IntN(len(w.cursors))]
}

// grab takes a churn animal no other request is using, or nil.
func (w *world) grab(rng *rand.Rand) *animal {
	n := len(w.churn)
	if n == 0 {
		return nil
	}
	off := rng.IntN(n)
	for i := range n {
		a := w.churn[(off+i)%n]
		if a.busy.CompareAndSwap(false, true) {
			return a
		}
	}
	return nil
}

func pick[T any](rng *rand.Rand, xs []T) T { return xs[rng.IntN(len(xs))] }
