package bench

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// scenario is one benchmark: next draws the request to send.
type scenario struct {
	name  string
	since string
	what  string // for the agent's report when the service is too slow
	next  func(w *world, rng *rand.Rand) op
}

// The checkpoints of docs/ROADMAP.md. Each runs at its version and every
// version after.
var scenarios = []scenario{
	{
		name: "lookup", since: "1.1.0", next: lookup,
		what: "filtered, paginated listings (vaccinated=true, limit=20, following next cursors), reads by id, and animals checked in and out (booked and cancelled from 3.0.0)",
	},
	{
		name: "rooms", since: "1.2.0", next: roomsOp,
		what: "room listings, single rooms and animal locations (for a date from 3.0.0) while animals move in and out",
	},
	{
		name: "placement", since: "2.1.0", next: placement,
		what: "placing animals into named rooms under the species, heat and friendliness rules, plus friendliness-filtered listings and room reads",
	},
	{
		name: "reservations", since: "3.0.0", next: reservations,
		what: "new reservations over date ranges against thousands of existing ones, reservation listings by date and room, and room reads for a date",
	},
	{
		name: "reports", since: "4.1.0", next: reports,
		what: "occupancy reports over one to three months and revenue reports by month over years and by day over a month, while reservations are booked, moved and cancelled",
	},
}

var (
	ok200    = []int{200}
	okCreate = []int{201, 409}
)

// lookup: filtered, paginated listing and reads by id, with check-in and
// check-out churn.
func lookup(w *world, rng *rand.Rand) op {
	switch x := rng.IntN(100); {
	case x < 45:
		q := url.Values{"vaccinated": {"true"}, "limit": {"20"}}
		if rng.IntN(2) == 0 {
			if c := w.cursor(rng); c != "" {
				q.Set("cursor", c)
			}
		}
		return op{method: "GET", path: w.animals + "?" + q.Encode(), ok: ok200, after: w.listCursor}
	case x < 80:
		return op{method: "GET", path: w.animalPath(pick(rng, w.seeded)), ok: ok200}
	default:
		return w.churnOp(rng, "")
	}
}

// roomsOp: room occupancy and location lookups during churn.
func roomsOp(w *world, rng *rand.Rand) op {
	date := w.dateQuery(rng)
	switch x := rng.IntN(100); {
	case x < 30:
		return op{method: "GET", path: "/rooms" + date, ok: ok200}
	case x < 60:
		return op{method: "GET", path: "/rooms/" + pick(rng, w.rooms) + date, ok: ok200}
	case x < 80:
		// Not being anywhere is an answer too: 404 (1.x) or 409 (2.0.0 on).
		return op{method: "GET", path: w.animalPath(pick(rng, w.churn)) + "/location" + date, ok: []int{200, 404, 409}}
	default:
		return w.churnOp(rng, "")
	}
}

// placement: the room rules (species, heat, friendliness) under mixed reads
// and writes. Placements into a named room often conflict; a 409 is an
// answer, not an error.
func placement(w *world, rng *rand.Rand) op {
	switch x := rng.IntN(100); {
	case x < 50:
		return w.churnOp(rng, pick(rng, w.rooms))
	case x < 75:
		species, q := "cat", url.Values{"dog_friendly": {"true"}, "limit": {"20"}}
		if rng.IntN(2) == 0 {
			species, q = "dog", url.Values{"cat_friendly": {"true"}, "limit": {"20"}}
		}
		if w.unified() {
			q.Set("species", species)
		}
		return op{method: "GET", path: w.register(species) + "?" + q.Encode(), ok: ok200}
	default:
		return op{method: "GET", path: "/rooms/" + pick(rng, w.rooms) + w.dateQuery(rng), ok: ok200}
	}
}

// reservations: bookings over long date ranges against many existing ones.
func reservations(w *world, rng *rand.Rand) op {
	switch x := rng.IntN(100); {
	case x < 50:
		return op{method: "POST", path: "/reservations", body: w.booking(rng, pick(rng, w.ready), rng.IntN(2) == 0), ok: okCreate}
	case x < 75:
		q := url.Values{"date": {date(w.night(rng))}, "room_id": {pick(rng, w.rooms)}, "limit": {"20"}}
		return op{method: "GET", path: "/reservations?" + q.Encode(), ok: ok200}
	default:
		return op{method: "GET", path: "/rooms/" + pick(rng, w.rooms) + w.dateQuery(rng), ok: ok200}
	}
}

// reports: the 4.1.0 reports over the seeded calendar, during churn.
func reports(w *world, rng *rand.Rand) op {
	switch x := rng.IntN(100); {
	case x < 35:
		from := w.night(rng)
		q := url.Values{"from": {date(from)}, "to": {date(from.AddDate(0, 0, 30+rng.IntN(61)))}}
		return op{method: "GET", path: "/reports/occupancy?" + q.Encode(), ok: ok200}
	case x < 55:
		q := url.Values{"from": {"2020-01-01"}, "to": {"2040-01-01"}, "group": {"month"}}
		return op{method: "GET", path: "/reports/revenue?" + q.Encode(), ok: ok200}
	case x < 70:
		from := time.Now().UTC().AddDate(0, 0, -rng.IntN(30))
		q := url.Values{"from": {date(from)}, "to": {date(from.AddDate(0, 1, 0))}}
		return op{method: "GET", path: "/reports/revenue?" + q.Encode(), ok: ok200}
	default:
		return w.churnOp(rng, "")
	}
}

// churnOp moves a churn animal in or out: check-in and check-out before
// 3.0.0, book and cancel from it. room, when set, asks for that room.
func (w *world) churnOp(rng *rand.Rand, room string) op {
	a := w.grab(rng)
	if a == nil {
		return op{method: "GET", path: w.animalPath(pick(rng, w.seeded)), ok: ok200}
	}
	release := func(fn func(int, []byte)) func(int, []byte) {
		return func(status int, body []byte) {
			fn(status, body)
			a.busy.Store(false)
		}
	}
	// A request that errors never reaches after; free the animal anyway
	// after the timeout so it isn't lost.
	time.AfterFunc(w.cfg.Timeout+time.Second, func() { a.busy.Store(false) })
	if w.v.AtLeast("3.0.0") {
		if a.booking != "" {
			id := a.booking
			return op{method: "DELETE", path: "/reservations/" + id, ok: []int{204, 404}, after: release(func(int, []byte) { a.booking = "" })}
		}
		body := w.booking(rng, a, false)
		if room != "" {
			body["room_id"] = room
		}
		return op{method: "POST", path: "/reservations", body: body, ok: okCreate, after: release(func(status int, b []byte) {
			if status == 201 {
				a.booking = idOf(b)
			}
		})}
	}
	if a.in {
		return op{method: "POST", path: w.animalPath(a) + "/check-out", ok: []int{200, 409}, after: release(func(int, []byte) { a.in = false })}
	}
	var body any
	if room != "" {
		body = map[string]any{"room_id": room}
	}
	// 409: no cage free, a room rule, or (rarely) already in.
	return op{method: "POST", path: w.animalPath(a) + "/check-in", body: body, ok: okCreate, after: release(func(status int, b []byte) {
		a.in = status == 201 || status == 409 && strings.Contains(string(b), "already_checked_in")
	})}
}

func (w *world) listCursor(status int, body []byte) {
	if status != 200 {
		return
	}
	var page struct {
		Next *string `json:"next_cursor"`
	}
	if json.Unmarshal(body, &page) == nil && page.Next != nil && *page.Next != "" {
		w.keepCursor(*page.Next)
	}
}

// Stays are booked in 2030 to 2032, far from today, so the "today" views
// stay cheap and the numbers don't depend on the date of the run.
var stayFrom = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

const stayDays = 3 * 365

func (w *world) night(rng *rand.Rand) time.Time { return stayFrom.AddDate(0, 0, rng.IntN(stayDays)) }

func (w *world) dateQuery(rng *rand.Rand) string {
	if !w.v.AtLeast("3.0.0") {
		return ""
	}
	return "?date=" + date(w.night(rng))
}

func (w *world) booking(rng *rand.Rand, a *animal, inRoom bool) map[string]any {
	start := w.night(rng)
	b := map[string]any{w.refKey(a): a.id, "start_date": date(start), "end_date": date(start.AddDate(0, 0, 1+rng.IntN(30)))}
	if inRoom {
		b["room_id"] = pick(rng, w.rooms)
	}
	return b
}

func date(t time.Time) string { return t.Format("2006-01-02") }

func idOf(body []byte) string {
	var v struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &v)
	return v.ID
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// ---- seeding -------------------------------------------------------------------

// seed fills the service through its API: animals (some unvaccinated, a mix
// of sexes, weights, heat and friendliness), rooms of mixed cages, and from
// 3.0.0 heat periods and existing reservations. It uses a fixed random
// sequence, so every run starts from the same data.
func (w *world) seed(ctx context.Context, progress func(Progress)) error {
	rng := rand.New(rand.NewPCG(42, 0x5eed))
	report := func() { progress(Progress{Scenario: "seed", Done: w.sent.Load()}) }
	call := func(o op) ([]byte, error) {
		start := time.Now()
		status, body, err := w.send(ctx, w.loader, o)
		n := w.sent.Add(1)
		if err != nil {
			return nil, fmt.Errorf("%s %s: no response after %s (request %d of the seed): %w", o.method, o.path, time.Since(start).Round(time.Millisecond), n, err)
		}
		if !contains(o.ok, status) {
			return nil, fmt.Errorf("%s %s: status %d: %.200s", o.method, o.path, status, body)
		}
		return body, nil
	}

	// A household of a few animals per owner, with phone numbers of this
	// seed's own.
	tag := time.Now().UnixNano() % 100_000
	// From 2.3.0 an owner has a list of numbers; the bench owners have one.
	owner := func(i int) map[string]any {
		ph := fmt.Sprintf("+358 41 %05d %04d", tag, i)
		if w.v.AtLeast("2.3.0") {
			return map[string]any{"name": fmt.Sprintf("Bench Owner %d", i), "phones": []any{ph}}
		}
		return map[string]any{"name": fmt.Sprintf("Bench Owner %d", i), "phone": ph}
	}

	// Rooms first, so check-ins have somewhere to go.
	if w.v.AtLeast("1.2.0") {
		nRooms := max(5, w.cfg.Animals/50)
		sizes := []string{"small", "small", "medium", "medium", "large"}
		for i := range nRooms {
			var cages []any
			for range 20 {
				c := map[string]any{"size": pick(rng, sizes)}
				if w.v.AtLeast("2.0.0") {
					c["species"] = []string{"any", "any", "dog", "cat"}[i%4]
					if w.v.AtLeast("4.0.0") && i%4 == 1 {
						c["closed"] = true
					}
				}
				cages = append(cages, c)
			}
			room := map[string]any{"name": fmt.Sprintf("bench-%d-%d", time.Now().UnixNano()%1e6, i), "cages": cages}
			if w.v.AtLeast("3.2.0") {
				loc, err := w.mainLocation(ctx)
				if err != nil {
					return err
				}
				room["location_id"] = loc
			}
			body, err := call(op{method: "POST", path: "/rooms", body: room, ok: []int{201}})
			if err != nil {
				return err
			}
			w.rooms = append(w.rooms, idOf(body))
		}
	}

	type job struct {
		in      map[string]any
		vacc    bool
		heat    bool
		species string
	}
	jobs := make([]job, w.cfg.Animals)
	for i := range jobs {
		j := job{species: "dog", vacc: rng.IntN(10) < 8}
		in := map[string]any{
			"name":     fmt.Sprintf("Bench %d", i),
			"sex":      pick(rng, []string{"male", "female"}),
			"neutered": rng.IntN(10) < 6,
			"owner":    owner(i / perOwner),
		}
		if w.v.AtLeast("2.0.0") && rng.IntN(10) < 3 {
			j.species = "cat"
		}
		// Drawn at every version, so the rest of the seed doesn't shift at 4.0.0.
		if bird := rng.IntN(10) == 0; bird && w.v.AtLeast("4.0.0") {
			j.species = "bird"
			delete(in, "neutered")
			in["flightless"] = i%2 == 0
		}
		if w.unified() {
			in["species"] = j.species
		}
		if w.v.AtLeast("1.1.1") {
			kg := float64(2+rng.IntN(430)) / 10
			if j.species != "dog" && w.v.AtLeast("2.1.0") {
				// From 2.1.0 cats, and later birds, are weighed in grams.
				in["weight_g"] = int(math.Round(kg * 1000))
			} else {
				in["weight_kg"] = kg
			}
		}
		intactFemaleDog := j.species == "dog" && in["sex"] == "female" && in["neutered"] == false
		if intactFemaleDog && rng.IntN(5) == 0 {
			if w.v.AtLeast("3.0.0") {
				j.heat = true
			} else if w.v.AtLeast("1.4.0") {
				in["in_heat"] = true
			}
		}
		if j.species == "cat" && w.v.AtLeast("2.1.0") {
			in["dog_friendly"] = rng.IntN(2) == 0
		}
		if j.species == "dog" && w.v.AtLeast("2.1.0") {
			in["cat_friendly"] = []any{true, false, nil}[rng.IntN(3)]
		}
		j.in = in
		jobs[i] = j
	}
	w.seeded = make([]*animal, len(jobs))
	w.owners = (len(jobs) + perOwner - 1) / perOwner
	if w.v.AtLeast("1.5.0") {
		// An import doesn't return ids, so the animals are listed back
		// through their owners and matched by name.
		lines := make([]line, len(jobs))
		for i := range jobs {
			lines[i] = line{species: jobs[i].species, json: mustJSON(jobs[i].in)}
		}
		ids, err := w.importAll(ctx, call, report, lines, owner)
		if err != nil {
			return err
		}
		for i, id := range ids {
			w.seeded[i] = &animal{id: id, species: jobs[i].species}
		}
		report()
	}
	err := parallel(ctx, len(jobs), report, func(i int) error {
		j := jobs[i]
		a := w.seeded[i]
		if a == nil {
			body, err := call(op{method: "POST", path: w.register(j.species), body: j.in, ok: []int{201}})
			if err != nil {
				return err
			}
			a = &animal{id: idOf(body), species: j.species}
			w.seeded[i] = a
		}
		if j.vacc && w.v.AtLeast("1.1.0") {
			types := []string{"rabies", "dhpp", "bordetella"}
			if j.species == "cat" {
				types = []string{"rabies", "fvrcp"}
			}
			if j.species == "bird" {
				types = []string{"polyomavirus"}
			}
			for _, t := range types {
				v := map[string]any{"type": t, "administered_on": "2020-01-01", "expires_on": "2099-01-01"}
				if _, err := call(op{method: "POST", path: w.animalPath(a) + "/vaccinations", body: v, ok: []int{201}}); err != nil {
					return err
				}
			}
		}
		if j.heat {
			r := rand.New(rand.NewPCG(uint64(i), 7))
			for k := range 3 {
				s := stayFrom.AddDate(0, 0, k*365+r.IntN(300))
				p := map[string]any{"start_date": date(s), "end_date": date(s.AddDate(0, 0, 7+r.IntN(14)))}
				if _, err := call(op{method: "POST", path: w.animalPath(a) + "/heat-periods", body: p, ok: []int{201}}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i, j := range jobs {
		if j.vacc || !w.v.AtLeast("1.1.0") {
			w.ready = append(w.ready, w.seeded[i])
		}
	}
	if len(w.ready) == 0 {
		return fmt.Errorf("no animal can be checked in")
	}
	w.churn = w.ready[:min(200, len(w.ready))]

	// Existing bookings, so new ones are checked against a full calendar.
	if w.v.AtLeast("3.0.0") {
		if len(w.ready) <= len(w.churn) {
			return fmt.Errorf("too few animals to seed bookings; raise the animal count")
		}
		n := w.cfg.Animals * 2
		bookings := make([]map[string]any, n)
		for i := range bookings {
			bookings[i] = w.booking(rng, pick(rng, w.ready[len(w.churn):]), rng.IntN(2) == 0)
		}
		if err := parallel(ctx, n, report, func(i int) error {
			_, err := call(op{method: "POST", path: "/reservations", body: bookings[i], ok: okCreate})
			return err
		}); err != nil {
			return err
		}
		w.booked = n
	}
	report()
	return nil
}

// line is one animal of an import.
type line struct{ species, json string }

// importLimit is the most lines one import takes.
const importLimit = 10_000

// importAll imports the lines in batches and returns the new animals' ids in
// line order. Line i is "Bench i" of owner(i / perOwner); the ids are listed
// back owner by owner.
func (w *world) importAll(ctx context.Context, call func(op) ([]byte, error), tick func(), lines []line, owner func(int) map[string]any) ([]string, error) {
	// One import per register: a species has its own before 5.0.0.
	var registers []string
	by := map[string][]string{}
	for _, l := range lines {
		r := w.register(l.species)
		if _, ok := by[r]; !ok {
			registers = append(registers, r)
		}
		by[r] = append(by[r], l.json)
	}
	for _, r := range registers {
		all := by[r]
		for i := 0; i < len(all); i += importLimit {
			chunk := all[i:min(i+importLimit, len(all))]
			body, err := call(op{method: "POST", path: r + "/import", raw: strings.Join(chunk, "\n") + "\n", ctype: "application/x-ndjson", ok: []int{200}})
			if err != nil {
				return nil, err
			}
			var res struct {
				Imported int `json:"imported"`
			}
			if json.Unmarshal(body, &res) != nil || res.Imported != len(chunk) {
				return nil, fmt.Errorf("import: %d of %d lines imported: %.300s", res.Imported, len(chunk), body)
			}
		}
	}
	ids := make([]string, len(lines))
	var found atomic.Int64
	err := parallel(ctx, (len(lines)+perOwner-1)/perOwner, tick, func(o int) error {
		rec := owner(o)
		ph := fmt.Sprint(rec["phone"])
		if list, ok := rec["phones"].([]any); ok {
			ph = fmt.Sprint(list[0])
		}
		body, err := call(op{method: "GET", path: "/owners?" + url.Values{"phone": {ph}}.Encode(), ok: []int{200}})
		if err != nil {
			return err
		}
		var owners struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		if json.Unmarshal(body, &owners) != nil || len(owners.Items) != 1 {
			return fmt.Errorf("GET /owners?phone=%s: want the one bench owner with that phone: %.200s", ph, body)
		}
		cursor, list := "", 0
		for {
			q := url.Values{"limit": {"100"}}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			body, err := call(op{method: "GET", path: "/owners/" + owners.Items[0].ID + registers[list] + "?" + q.Encode(), ok: []int{200}})
			if err != nil {
				return err
			}
			var page struct {
				Items []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"items"`
				Next *string `json:"next_cursor"`
			}
			if err := json.Unmarshal(body, &page); err != nil {
				return fmt.Errorf("listing a bench owner's animals: %w", err)
			}
			for _, it := range page.Items {
				var i int
				if _, err := fmt.Sscanf(it.Name, "Bench %d", &i); err != nil || i < 0 || i >= len(ids) || i/perOwner != o {
					return fmt.Errorf("bench owner %d has an animal named %q that it didn't import", o, it.Name)
				}
				if ids[i] == "" {
					found.Add(1)
				}
				ids[i] = it.ID
			}
			if page.Next != nil && *page.Next != "" {
				cursor = *page.Next
				continue
			}
			if cursor, list = "", list+1; list == len(registers) {
				return nil
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if int(found.Load()) != len(lines) {
		return nil, fmt.Errorf("the bench owners have %d animals after importing %d", found.Load(), len(lines))
	}
	return ids, nil
}

// perOwner is how many seeded animals share an owner.
const perOwner = 4

// seedWorkers is how many seed requests are in flight at once.
const seedWorkers = 16

// parallel runs fn for 0..n-1 on a few workers and stops at the first error.
func parallel(ctx context.Context, n int, tick func(), fn func(int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	next := atomic.Int64{}
	var wg sync.WaitGroup
	for range seedWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				i := int(next.Add(1) - 1)
				if i >= n {
					return
				}
				if err := fn(i); err != nil {
					cancel(err)
					return
				}
				if i%200 == 0 {
					tick()
				}
			}
		}()
	}
	wg.Wait()
	return context.Cause(ctx)
}

func contains(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// mainLocation is the id of location MAIN, where seeded rooms go (3.2.0 on).
func (w *world) mainLocation(ctx context.Context) (string, error) {
	status, body, err := w.do(ctx, op{method: "GET", path: "/locations?code=MAIN"})
	if err != nil {
		return "", err
	}
	var list []struct {
		ID string `json:"id"`
	}
	if status != 200 || json.Unmarshal(body, &list) != nil || len(list) != 1 {
		return "", fmt.Errorf("GET /locations?code=MAIN: status %d: %.200s", status, body)
	}
	return list[0].ID, nil
}
