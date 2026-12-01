package suite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
)

func init() {
	openapi3filter.RegisterBodyDecoder("application/problem+json", openapi3filter.JSONBodyDecoder)
}

// Env is everything a test run shares: the target, the spec and the version.
type Env struct {
	BaseURL string
	Version Version
	// Header is sent with every request (a login token, say); a test's own
	// headers win.
	Header map[string]string
	// Workspace is the service's source folder, for files the spec asks
	// the agent to leave there (credentials.json).
	Workspace string
	Spec      *openapi3.T
	// Prefix is put before every path: where an older API is mounted.
	Prefix  string
	router  routers.Router
	http    *http.Client
	specDir string    // holds <version>/openapi.yaml
	parent  *Env      // the service's own API, when this is a mount
	mounts  *sync.Map // prefix+version -> *Env, shared by an Env and its mounts
}

// Mounted is the API of version as, served by the same service under
// prefix. It shares the service's headers, so a login applies to it too.
func (e *Env) Mounted(prefix string, as Version) (*Env, error) {
	key := prefix + "@" + as.String()
	if m, ok := e.mounts.Load(key); ok {
		return m.(*Env), nil
	}
	m, err := NewEnv(e.BaseURL+prefix, filepath.Join(e.specDir, as.String(), "openapi.yaml"), as)
	if err != nil {
		return nil, err
	}
	m.BaseURL, m.Prefix, m.parent, m.mounts = e.BaseURL, prefix, e, e.mounts
	got, _ := e.mounts.LoadOrStore(key, m)
	return got.(*Env), nil
}

// header is what every request carries: the service's own, even through a
// mount.
func (e *Env) header() map[string]string {
	if e.parent != nil {
		return e.parent.header()
	}
	return e.Header
}

// NewEnv loads and validates the spec and points it at baseURL.
func NewEnv(baseURL, specPath string, v Version) (*Env, error) {
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(specPath)
	if err != nil {
		return nil, fmt.Errorf("load spec: %w", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		return nil, fmt.Errorf("spec %s is invalid: %w", specPath, err)
	}
	if doc.Info.Version != v.String() {
		return nil, fmt.Errorf("spec %s is version %s, but tests were asked for %s", specPath, doc.Info.Version, v)
	}
	baseURL = strings.TrimRight(baseURL, "/")
	doc.Servers = openapi3.Servers{{URL: baseURL}}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("route spec: %w", err)
	}
	return &Env{
		BaseURL: baseURL,
		Version: v,
		Spec:    doc,
		router:  router,
		http:    &http.Client{Timeout: 10 * time.Second},
		specDir: filepath.Dir(filepath.Dir(specPath)),
		mounts:  &sync.Map{},
	}, nil
}

// Req is a request as the agent will see it in a failure report.
type Req struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Body   string `json:"body,omitempty"`
}

func (r Req) String() string {
	s := r.Method + " " + r.Path
	if r.Body != "" {
		s += "\n" + r.Body
	}
	return s
}

// Resp is a response, decoded when it is JSON.
type Resp struct {
	Req         Req
	Route       string // the spec's path template, e.g. /dogs/{dog_id}, or the raw path
	Status      int
	Header      http.Header
	Raw         []byte
	JSON        any // decoded body, nil if not JSON
	ContentType string
}

// Obj returns the body as an object, failing the test if it is not one.
func (r *Resp) Obj(t *T) map[string]any {
	m, ok := r.JSON.(map[string]any)
	if !ok {
		t.Fatalf(r, "response body is not a JSON object", "a JSON object", snippet(r.Raw))
	}
	return m
}

// Arr returns the body as an array, failing the test if it is not one.
func (r *Resp) Arr(t *T) []any {
	a, ok := r.JSON.([]any)
	if !ok {
		t.Fatalf(r, "response body is not a JSON array", "a JSON array", snippet(r.Raw))
	}
	return a
}

// Body is how a request body is given: nil for none, string for raw text,
// anything else is marshalled to JSON.
type Body = any

// Do sends a request and checks the response against the spec. A contract
// violation is recorded as a failure but does not stop the test.
func (t *T) Do(method, path string, body Body) *Resp {
	return t.DoWith(method, path, body, nil)
}

// DoWith is Do with extra request headers, which replace the defaults
// (Content-Type, say, or Authorization).
func (t *T) DoWith(method, path string, body Body, headers map[string]string) *Resp {
	env := t.env
	var raw []byte
	switch b := body.(type) {
	case nil:
	case string:
		raw = []byte(b)
	case []byte:
		raw = b
	default:
		var err error
		raw, err = json.Marshal(b)
		if err != nil {
			panic(fmt.Sprintf("marshal request body: %v", err))
		}
	}
	path = env.Prefix + path
	rec := Req{Method: method, Path: path, Body: string(raw)}
	req, err := http.NewRequest(method, env.BaseURL+path, bytes.NewReader(raw))
	if err != nil {
		panic(fmt.Sprintf("build request: %v", err))
	}
	if raw != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json, application/problem+json")
	for k, v := range env.header() {
		req.Header.Set(k, v)
	}
	for k, v := range headers {
		if v == "" {
			req.Header.Del(k)
		} else {
			req.Header.Set(k, v)
		}
	}

	httpResp, err := env.http.Do(req)
	if err != nil {
		t.record(Failure{
			Kind:     KindTransport,
			Request:  &rec,
			Message:  "the request failed before a response arrived",
			Actual:   err.Error(),
			GroupKey: "transport|" + transportReason(err),
		})
		panic(abort{})
	}
	defer httpResp.Body.Close()
	respRaw, _ := io.ReadAll(httpResp.Body)

	resp := &Resp{
		Req:         rec,
		Route:       path,
		Status:      httpResp.StatusCode,
		Header:      httpResp.Header,
		Raw:         respRaw,
		ContentType: httpResp.Header.Get("Content-Type"),
	}
	if len(respRaw) > 0 {
		var v any
		if json.Unmarshal(respRaw, &v) == nil {
			resp.JSON = v
		}
	}
	t.checkContract(req, raw, resp)
	return resp
}

func (t *T) checkContract(req *http.Request, reqBody []byte, resp *Resp) {
	// Route against a copy whose body is readable again.
	routeReq := req.Clone(context.Background())
	routeReq.Body = io.NopCloser(bytes.NewReader(reqBody))
	route, params, err := t.env.router.FindRoute(routeReq)
	if err != nil {
		// The test called a path the spec doesn't have. That is a test bug
		// unless the test is checking that a removed path is gone.
		return
	}
	resp.Route = t.env.Prefix + route.Path
	in := &openapi3filter.RequestValidationInput{
		Request:    routeReq,
		PathParams: params,
		Route:      route,
		Options:    &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
	}
	out := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: in,
		Status:                 resp.Status,
		Header:                 resp.Header,
		Options: &openapi3filter.Options{
			IncludeResponseStatus: true,
			MultiError:            true,
		},
	}
	out.SetBodyBytes(resp.Raw)
	err = openapi3filter.ValidateResponse(context.Background(), out)
	if err == nil {
		return
	}
	for _, reason := range contractReasons(err) {
		t.record(Failure{
			Kind:     KindContract,
			Request:  &resp.Req,
			Message:  "response does not match the spec: " + normaliseReason(reason),
			Expected: "a response that matches the spec for this status code",
			Actual:   fmt.Sprintf("%d %s\n%s", resp.Status, resp.ContentType, snippet(resp.Raw)),
			Detail:   reason,
			// Keyed on the reason alone: a schema mistake shows up on every
			// endpoint returning that schema, and is one fix.
			GroupKey: "contract|" + normaliseReason(reason),
		})
	}
}

func contractReasons(err error) []string {
	var out []string
	if me, ok := err.(openapi3.MultiError); ok {
		for _, e := range me {
			out = append(out, contractReasons(e)...)
		}
		return out
	}
	if re, ok := err.(*openapi3filter.ResponseError); ok && re.Err != nil {
		if me, ok := re.Err.(openapi3.MultiError); ok {
			for _, e := range me {
				out = append(out, re.Reason+": "+firstLine(e.Error()))
			}
			return out
		}
		return []string{firstLine(re.Error())}
	}
	return []string{firstLine(err.Error())}
}

func transportReason(err error) string {
	var ue *url.Error
	msg := err.Error()
	if e, ok := err.(*url.Error); ok {
		ue = e
		msg = ue.Err.Error()
	}
	switch {
	case strings.Contains(msg, "connection refused"):
		return "connection refused"
	case strings.Contains(msg, "Timeout") || strings.Contains(msg, "deadline"):
		return "timeout"
	case strings.Contains(msg, "EOF"), strings.Contains(msg, "reset"):
		return "connection closed"
	}
	return msg
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return strings.TrimSpace(s)
}

func snippet(b []byte) string {
	const max = 600
	s := string(b)
	if len(s) > max {
		return s[:max] + "…"
	}
	if s == "" {
		return "(empty body)"
	}
	return s
}
