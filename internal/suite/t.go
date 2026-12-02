package suite

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
)

// Failure kinds, in the order the report lists them.
const (
	KindTransport = "transport" // no response at all
	KindStatus    = "status"    // wrong status code
	KindBody      = "body"      // right status, wrong content
	KindContract  = "contract"  // response does not match the spec's schema
	KindHarness   = "harness"   // the test itself broke; not the agent's fault
)

// Failure is one thing that went wrong, described for the agent.
type Failure struct {
	TestID   string `json:"test_id"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
	Rule     string `json:"rule,omitempty"`
	Request  *Req   `json:"request,omitempty"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Detail   string `json:"detail,omitempty"`
	// GroupKey identifies the root cause. Failures with the same key are
	// reported once, with a count and the tests they affected.
	GroupKey string `json:"group_key"`
}

// T is handed to each test.
type T struct {
	env      *Env
	test     Test
	failures []Failure
}

func (t *T) Version() Version { return t.env.Version }

// Prefix is where the API under test is mounted ("/v1"), or "".
func (t *T) Prefix() string { return t.env.Prefix }

// Workspace is the service's source folder ("" when unknown).
func (t *T) Workspace() string { return t.root().Workspace }

// SetHeader sets a header every later request carries, in every test
// (an empty value removes it).
func (t *T) SetHeader(k, v string) {
	e := t.root()
	h := map[string]string{}
	for hk, hv := range e.Header {
		h[hk] = hv
	}
	if v == "" {
		delete(h, k)
	} else {
		h[k] = v
	}
	e.Header = h
}

func (t *T) root() *Env {
	e := t.env
	for e.parent != nil {
		e = e.parent
	}
	return e
}

func (t *T) record(f Failure) {
	f.TestID = t.test.ID
	if f.Rule == "" {
		f.Rule = t.test.Rule
	}
	t.failures = append(t.failures, f)
}

// Failed reports whether anything has failed so far.
func (t *T) Failed() bool { return len(t.failures) > 0 }

// Fatalf records a body failure tied to r and stops the test.
func (t *T) Fatalf(r *Resp, what, expected, actual string) {
	t.fail(r, what, expected, actual)
	panic(abort{})
}

func (t *T) fail(r *Resp, what, expected, actual string) {
	f := Failure{Kind: KindBody, Message: what, Expected: expected, Actual: actual}
	key := "body|" + what
	if r != nil {
		f.Request = &r.Req
		key = "body|" + r.Req.Method + " " + r.Route + "|" + what
	}
	f.GroupKey = key
	t.record(f)
}

// Status requires the status code. On mismatch the test stops, since what
// follows usually depends on it.
func (t *T) Status(r *Resp, want int) {
	if r.Status == want {
		return
	}
	actual := fmt.Sprintf("%d", r.Status)
	if len(r.Raw) > 0 {
		actual += "\n" + snippet(r.Raw)
	}
	t.record(Failure{
		Kind:     KindStatus,
		Message:  fmt.Sprintf("%s %s should return %d, got %d", r.Req.Method, r.Route, want, r.Status),
		Request:  &r.Req,
		Expected: fmt.Sprintf("%d", want),
		Actual:   actual,
		GroupKey: fmt.Sprintf("status|%s %s|%d|%d", r.Req.Method, r.Route, want, r.Status),
	})
	panic(abort{})
}

// Error requires an error response with the given status and code. It
// reads the code from `error` (1.x) or `code` (2.x and later).
func (t *T) Error(r *Resp, status int, code string) {
	t.Status(r, status)
	body, _ := r.JSON.(map[string]any)
	got, _ := body["error"].(string)
	field := "error"
	if t.Version().AtLeast("2.0.0") {
		got, _ = body["code"].(string)
		field = "code"
	}
	if got != code {
		t.record(Failure{
			Kind:     KindBody,
			Message:  fmt.Sprintf("%s %s should fail with %s `%s`", r.Req.Method, r.Route, field, code),
			Request:  &r.Req,
			Expected: fmt.Sprintf("%d with %s %q", status, field, code),
			Actual:   fmt.Sprintf("%d with %s %q\n%s", r.Status, field, got, snippet(r.Raw)),
			GroupKey: fmt.Sprintf("errcode|%s %s|%s|%s", r.Req.Method, r.Route, code, got),
		})
		panic(abort{})
	}
}

// Equal checks a value. what names the thing being checked, e.g.
// "dog.name echoes the request". It does not stop the test.
func (t *T) Equal(r *Resp, what string, want, got any) bool {
	if jsonEqual(want, got) {
		return true
	}
	t.fail(r, what, show(want), show(got))
	return false
}

// True checks a condition. It does not stop the test.
func (t *T) True(r *Resp, what string, ok bool, expected, actual string) bool {
	if !ok {
		t.fail(r, what, expected, actual)
	}
	return ok
}

// Require is True that stops the test on failure.
func (t *T) Require(r *Resp, what string, ok bool, expected, actual string) {
	if !t.True(r, what, ok, expected, actual) {
		panic(abort{})
	}
}

// Show formats a value the way failure reports do.
func Show(v any) string { return show(v) }

func show(v any) string {
	if s, ok := v.(string); ok {
		return fmt.Sprintf("%q", s)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// jsonEqual compares values the way JSON does: all numbers are float64.
func jsonEqual(a, b any) bool {
	return reflect.DeepEqual(normalise(a), normalise(b))
}

func normalise(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var out any
	_ = json.Unmarshal(b, &out)
	if f, ok := out.(float64); ok && f == math.Trunc(f) {
		return f
	}
	return out
}

var (
	reQuoted = regexp.MustCompile(`"[^"]*"`)
	reNumber = regexp.MustCompile(`\b\d+(\.\d+)?\b`)
)

// normaliseReason strips values from a validator message so that the same
// mistake made with different data groups together.
func normaliseReason(s string) string {
	s = reQuoted.ReplaceAllStringFunc(s, func(q string) string {
		// keep property paths and names, drop long values
		if len(q) <= 32 && !strings.ContainsAny(q, " :") {
			return q
		}
		return `"…"`
	})
	return reNumber.ReplaceAllString(s, "N")
}
