package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var vaccineTypes = []string{"rabies", "dhpp", "bordetella"}

type owner struct {
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type dog struct {
	seq       int64
	ID        string
	Name      string
	Breed     *string
	BirthDate *string
	Sex       string
	Neutered  bool
	WeightKg  *float64
	Owner     owner
	Notes     *string
	CreatedAt string
	UpdatedAt string

	openVisit *visit
	visits    []*visit // oldest first
	vaccs     []*vaccination
}

type visit struct {
	seq          int64
	ID           string
	DogID        string
	CheckedInAt  string
	CheckedOutAt *string
	DroppedOffBy *string
}

type vaccination struct {
	seq            int64
	ID             string
	DogID          string
	Type           string
	AdministeredOn string
	ExpiresOn      string
	CreatedAt      string
}

type server struct {
	v    version
	mu   sync.Mutex
	seq  int64
	dogs map[string]*dog
	// order holds dogs by creation; deleted dogs are removed.
	order []*dog
}

func newServer(v version) *server {
	return &server{v: v, dogs: map[string]*dog{}}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /dogs", s.listDogs)
	mux.HandleFunc("POST /dogs", s.createDog)
	mux.HandleFunc("GET /dogs/{dog_id}", s.getDog)
	mux.HandleFunc("PUT /dogs/{dog_id}", s.replaceDog)
	mux.HandleFunc("DELETE /dogs/{dog_id}", s.deleteDog)
	mux.HandleFunc("POST /dogs/{dog_id}/check-in", s.checkIn)
	mux.HandleFunc("POST /dogs/{dog_id}/check-out", s.checkOut)
	mux.HandleFunc("GET /dogs/{dog_id}/visits", s.listVisits)
	if s.v.atLeast("1.1.0") {
		mux.HandleFunc("GET /dogs/{dog_id}/vaccinations", s.listVaccinations)
		mux.HandleFunc("POST /dogs/{dog_id}/vaccinations", s.addVaccination)
		mux.HandleFunc("DELETE /dogs/{dog_id}/vaccinations/{vaccination_id}", s.deleteVaccination)
	}
	return mux
}

// ---- helpers ---------------------------------------------------------------

type apiError struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

func (e *apiError) Error() string { return e.Message }

func errf(status int, code, format string, args ...any) *apiError {
	return &apiError{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func invalid(format string, args ...any) *apiError {
	return errf(400, "validation_failed", format, args...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, e *apiError) {
	body := map[string]any{"error": e.Code, "message": e.Message}
	if e.Details != nil {
		body["details"] = e.Details
	}
	writeJSON(w, e.Status, body)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func today() string { return time.Now().UTC().Format("2006-01-02") }

func (s *server) nextSeq() int64 { s.seq++; return s.seq }

func (s *server) findDog(id string) (*dog, *apiError) {
	d, ok := s.dogs[id]
	if !ok {
		return nil, errf(404, "not_found", "dog %s not found", id)
	}
	return d, nil
}

// fields decodes a JSON object body, rejecting anything else.
func fields(r *http.Request, allowEmpty bool) (map[string]json.RawMessage, *apiError) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, invalid("could not read body")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		if allowEmpty {
			return map[string]json.RawMessage{}, nil
		}
		return nil, invalid("request body is required")
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, invalid("request body must be a JSON object")
	}
	return m, nil
}

func isNull(raw json.RawMessage) bool { return raw == nil || string(bytes.TrimSpace(raw)) == "null" }

func onlyKeys(m map[string]json.RawMessage, allowed ...string) *apiError {
	ok := map[string]bool{}
	for _, k := range allowed {
		ok[k] = true
	}
	for k := range m {
		if !ok[k] {
			return invalid("unknown field %q", k)
		}
	}
	return nil
}

func str(m map[string]json.RawMessage, key string, required, nullable bool, minLen, maxLen int) (*string, *apiError) {
	raw, present := m[key]
	if !present || isNull(raw) {
		if required && (!present || !nullable) {
			return nil, invalid("%s is required", key)
		}
		return nil, nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, invalid("%s must be a string", key)
	}
	n := utf8.RuneCountInString(v)
	if n < minLen {
		return nil, invalid("%s must not be empty", key)
	}
	if maxLen > 0 && n > maxLen {
		return nil, invalid("%s must be at most %d characters", key, maxLen)
	}
	return &v, nil
}

func dateField(m map[string]json.RawMessage, key string, required bool) (*string, *apiError) {
	v, e := str(m, key, required, false, 0, 0)
	if e != nil || v == nil {
		return v, e
	}
	if _, err := time.Parse("2006-01-02", *v); err != nil {
		return nil, invalid("%s must be a date (YYYY-MM-DD)", key)
	}
	return v, nil
}

func boolean(m map[string]json.RawMessage, key string) (bool, *apiError) {
	raw, ok := m[key]
	if !ok || isNull(raw) {
		return false, invalid("%s is required", key)
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, invalid("%s must be a boolean", key)
	}
	return b, nil
}

// roundKg rounds to one decimal, half away from zero.
func roundKg(x float64) float64 { return math.Round(x*10) / 10 }

// ---- dogs ------------------------------------------------------------------

func (s *server) parseDog(r *http.Request) (*dog, *apiError) {
	m, e := fields(r, false)
	if e != nil {
		return nil, e
	}
	allowed := []string{"name", "breed", "birth_date", "sex", "neutered", "owner", "notes"}
	if s.v.atLeast("1.1.1") {
		allowed = append(allowed, "weight_kg")
	}
	if e := onlyKeys(m, allowed...); e != nil {
		return nil, e
	}
	d := &dog{}
	name, e := str(m, "name", true, false, 1, 100)
	if e != nil {
		return nil, e
	}
	d.Name = *name
	if d.Breed, e = str(m, "breed", false, true, 0, 100); e != nil {
		return nil, e
	}
	if d.BirthDate, e = dateField(m, "birth_date", false); e != nil {
		return nil, e
	}
	if d.BirthDate != nil && *d.BirthDate > today() {
		return nil, invalid("birth_date must not be in the future")
	}
	sex, e := str(m, "sex", true, false, 0, 0)
	if e != nil {
		return nil, e
	}
	if *sex != "male" && *sex != "female" {
		return nil, invalid("sex must be male or female")
	}
	d.Sex = *sex
	if d.Neutered, e = boolean(m, "neutered"); e != nil {
		return nil, e
	}
	ownerRaw, ok := m["owner"]
	if !ok || isNull(ownerRaw) {
		return nil, invalid("owner is required")
	}
	var om map[string]json.RawMessage
	if err := json.Unmarshal(ownerRaw, &om); err != nil || om == nil {
		return nil, invalid("owner must be an object")
	}
	if e := onlyKeys(om, "name", "phone"); e != nil {
		return nil, e
	}
	on, e := str(om, "name", true, false, 1, 200)
	if e != nil {
		return nil, invalid("owner.%s", e.Message)
	}
	op, e := str(om, "phone", true, false, 1, 40)
	if e != nil {
		return nil, invalid("owner.%s", e.Message)
	}
	d.Owner = owner{Name: *on, Phone: *op}
	if d.Notes, e = str(m, "notes", false, true, 0, 2000); e != nil {
		return nil, e
	}
	if raw, ok := m["weight_kg"]; ok && !isNull(raw) {
		var w float64
		if err := json.Unmarshal(raw, &w); err != nil {
			return nil, invalid("weight_kg must be a number")
		}
		if w <= 0 || w > 120 {
			return nil, invalid("weight_kg must be greater than 0 and at most 120")
		}
		w = roundKg(w)
		d.WeightKg = &w
	}
	return d, nil
}

func (s *server) vaccinated(d *dog) bool { return len(s.missingVaccines(d)) == 0 }

func (s *server) missingVaccines(d *dog) []string {
	t := today()
	var missing []string
	for _, typ := range vaccineTypes {
		ok := false
		for _, v := range d.vaccs {
			if v.Type == typ && v.ExpiresOn >= t {
				ok = true
				break
			}
		}
		if !ok {
			missing = append(missing, typ)
		}
	}
	return missing
}

func (s *server) dogJSON(d *dog) map[string]any {
	out := map[string]any{
		"id":         d.ID,
		"name":       d.Name,
		"breed":      d.Breed,
		"birth_date": d.BirthDate,
		"sex":        d.Sex,
		"neutered":   d.Neutered,
		"owner":      d.Owner,
		"notes":      d.Notes,
		"checked_in": d.openVisit != nil,
		"created_at": d.CreatedAt,
		"updated_at": d.UpdatedAt,
	}
	if s.v.atLeast("1.1.0") {
		out["vaccinated"] = s.vaccinated(d)
	}
	if s.v.atLeast("1.1.1") {
		out["weight_kg"] = d.WeightKg
	}
	return out
}

func (s *server) createDog(w http.ResponseWriter, r *http.Request) {
	d, e := s.parseDog(r)
	if e != nil {
		writeErr(w, e)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d.seq = s.nextSeq()
	d.ID = newID()
	d.CreatedAt = now()
	d.UpdatedAt = d.CreatedAt
	s.dogs[d.ID] = d
	s.order = append(s.order, d)
	w.Header().Set("Location", "/dogs/"+d.ID)
	writeJSON(w, 201, s.dogJSON(d))
}

func (s *server) getDog(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	writeJSON(w, 200, s.dogJSON(d))
}

func (s *server) replaceDog(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	_, e := s.findDog(r.PathValue("dog_id"))
	s.mu.Unlock()
	if e != nil {
		writeErr(w, e)
		return
	}
	in, e := s.parseDog(r)
	if e != nil {
		writeErr(w, e)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	d.Name, d.Breed, d.BirthDate, d.Sex = in.Name, in.Breed, in.BirthDate, in.Sex
	d.Neutered, d.Owner, d.Notes, d.WeightKg = in.Neutered, in.Owner, in.Notes, in.WeightKg
	d.UpdatedAt = now()
	writeJSON(w, 200, s.dogJSON(d))
}

func (s *server) deleteDog(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	if d.openVisit != nil {
		writeErr(w, errf(409, "dog_checked_in", "dog %s is checked in", d.ID))
		return
	}
	delete(s.dogs, d.ID)
	for i, o := range s.order {
		if o == d {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	w.WriteHeader(204)
}

// ---- pagination -----------------------------------------------------------

type page struct {
	limit  int
	cursor int64 // 0 = start
}

func (s *server) parsePage(r *http.Request) (page, *apiError) {
	p := page{limit: 20}
	q := r.URL.Query()
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n < 1 || n > 100 {
			return p, invalid("limit must be an integer from 1 to 100")
		}
		p.limit = n
	}
	if c := q.Get("cursor"); c != "" {
		n, err := strconv.ParseInt(strings.TrimPrefix(c, "c_"), 10, 64)
		if !strings.HasPrefix(c, "c_") || err != nil || n <= 0 {
			return p, errf(400, "invalid_cursor", "cursor %q is not valid", c)
		}
		p.cursor = n
	}
	return p, nil
}

func cursorOf(seq int64) string { return "c_" + strconv.FormatInt(seq, 10) }

func boolParam(r *http.Request, key string) (*bool, *apiError) {
	v := r.URL.Query().Get(key)
	if v == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil || (v != "true" && v != "false") {
		return nil, invalid("%s must be true or false", key)
	}
	return &b, nil
}

func (s *server) listDogs(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.v.atLeast("1.1.0") {
		out := make([]any, 0, len(s.order))
		for _, d := range s.order {
			out = append(out, s.dogJSON(d))
		}
		writeJSON(w, 200, out)
		return
	}
	p, e := s.parsePage(r)
	if e != nil {
		writeErr(w, e)
		return
	}
	vacc, e := boolParam(r, "vaccinated")
	if e != nil {
		writeErr(w, e)
		return
	}
	present, e := boolParam(r, "present")
	if e != nil {
		writeErr(w, e)
		return
	}
	items := []any{}
	var next any
	for _, d := range s.order {
		if d.seq <= p.cursor {
			continue
		}
		if vacc != nil && s.vaccinated(d) != *vacc {
			continue
		}
		if present != nil && (d.openVisit != nil) != *present {
			continue
		}
		if len(items) == p.limit {
			next = cursorOf(lastSeq(items))
			break
		}
		items = append(items, s.dogJSON(d))
		setSeq(items, d.seq)
	}
	writeJSON(w, 200, map[string]any{"items": stripSeq(items), "next_cursor": next})
}

// The seq of the last item is tracked alongside the JSON while paging.
type seqItem struct {
	seq  int64
	body any
}

func setSeq(items []any, seq int64) {
	items[len(items)-1] = seqItem{seq: seq, body: items[len(items)-1]}
}

func lastSeq(items []any) int64 { return items[len(items)-1].(seqItem).seq }

func stripSeq(items []any) []any {
	for i, it := range items {
		if si, ok := it.(seqItem); ok {
			items[i] = si.body
		}
	}
	return items
}

// ---- visits ----------------------------------------------------------------

func visitJSON(v *visit) map[string]any {
	return map[string]any{
		"id":             v.ID,
		"dog_id":         v.DogID,
		"checked_in_at":  v.CheckedInAt,
		"checked_out_at": v.CheckedOutAt,
		"dropped_off_by": v.DroppedOffBy,
	}
}

func (s *server) checkIn(w http.ResponseWriter, r *http.Request) {
	m, e := fields(r, true)
	if e == nil {
		e = onlyKeys(m, "dropped_off_by")
	}
	var by *string
	if e == nil {
		by, e = str(m, "dropped_off_by", false, true, 0, 200)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, nf := s.findDog(r.PathValue("dog_id"))
	if nf != nil {
		writeErr(w, nf)
		return
	}
	if e != nil {
		writeErr(w, e)
		return
	}
	if d.openVisit != nil {
		writeErr(w, errf(409, "already_checked_in", "dog %s is already checked in", d.ID))
		return
	}
	if s.v.atLeast("1.1.0") {
		if missing := s.missingVaccines(d); len(missing) > 0 {
			ae := errf(409, "vaccination_missing", "dog %s is missing vaccinations: %s", d.ID, strings.Join(missing, ", "))
			ae.Details = map[string]any{"missing": missing}
			writeErr(w, ae)
			return
		}
	}
	v := &visit{seq: s.nextSeq(), ID: newID(), DogID: d.ID, CheckedInAt: now(), DroppedOffBy: by}
	d.openVisit = v
	d.visits = append(d.visits, v)
	writeJSON(w, 201, visitJSON(v))
}

func (s *server) checkOut(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	if d.openVisit == nil {
		writeErr(w, errf(409, "not_checked_in", "dog %s is not checked in", d.ID))
		return
	}
	t := now()
	d.openVisit.CheckedOutAt = &t
	v := d.openVisit
	d.openVisit = nil
	writeJSON(w, 200, visitJSON(v))
}

func (s *server) listVisits(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	if !s.v.atLeast("1.1.0") {
		out := []any{}
		for i := len(d.visits) - 1; i >= 0; i-- {
			out = append(out, visitJSON(d.visits[i]))
		}
		writeJSON(w, 200, out)
		return
	}
	p, e := s.parsePage(r)
	if e != nil {
		writeErr(w, e)
		return
	}
	items := []any{}
	var next any
	for i := len(d.visits) - 1; i >= 0; i-- {
		v := d.visits[i]
		if p.cursor != 0 && v.seq >= p.cursor {
			continue
		}
		if len(items) == p.limit {
			next = cursorOf(lastSeq(items))
			break
		}
		items = append(items, visitJSON(v))
		setSeq(items, v.seq)
	}
	writeJSON(w, 200, map[string]any{"items": stripSeq(items), "next_cursor": next})
}

// ---- vaccinations ----------------------------------------------------------

func vaccJSON(v *vaccination) map[string]any {
	return map[string]any{
		"id":              v.ID,
		"dog_id":          v.DogID,
		"type":            v.Type,
		"administered_on": v.AdministeredOn,
		"expires_on":      v.ExpiresOn,
		"created_at":      v.CreatedAt,
	}
}

func (s *server) addVaccination(w http.ResponseWriter, r *http.Request) {
	m, e := fields(r, false)
	if e == nil {
		e = onlyKeys(m, "type", "administered_on", "expires_on")
	}
	var typ, adm, exp *string
	if e == nil {
		typ, e = str(m, "type", true, false, 0, 0)
	}
	if e == nil {
		adm, e = dateField(m, "administered_on", true)
	}
	if e == nil {
		exp, e = dateField(m, "expires_on", true)
	}
	if e == nil {
		known := false
		for _, t := range vaccineTypes {
			known = known || t == *typ
		}
		if !known {
			e = invalid("type must be one of %s", strings.Join(vaccineTypes, ", "))
		} else if *exp <= *adm {
			e = invalid("expires_on must be after administered_on")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d, nf := s.findDog(r.PathValue("dog_id"))
	if nf != nil {
		writeErr(w, nf)
		return
	}
	if e != nil {
		writeErr(w, e)
		return
	}
	v := &vaccination{seq: s.nextSeq(), ID: newID(), DogID: d.ID, Type: *typ, AdministeredOn: *adm, ExpiresOn: *exp, CreatedAt: now()}
	d.vaccs = append(d.vaccs, v)
	writeJSON(w, 201, vaccJSON(v))
}

func (s *server) listVaccinations(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	vs := append([]*vaccination{}, d.vaccs...)
	sort.SliceStable(vs, func(i, j int) bool {
		if vs[i].AdministeredOn != vs[j].AdministeredOn {
			return vs[i].AdministeredOn > vs[j].AdministeredOn
		}
		return vs[i].seq > vs[j].seq
	})
	out := make([]any, 0, len(vs))
	for _, v := range vs {
		out = append(out, vaccJSON(v))
	}
	writeJSON(w, 200, out)
}

func (s *server) deleteVaccination(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, e := s.findDog(r.PathValue("dog_id"))
	if e != nil {
		writeErr(w, e)
		return
	}
	id := r.PathValue("vaccination_id")
	for i, v := range d.vaccs {
		if v.ID == id {
			d.vaccs = append(d.vaccs[:i], d.vaccs[i+1:]...)
			w.WriteHeader(204)
			return
		}
	}
	writeErr(w, errf(404, "not_found", "vaccination %s not found", id))
}
