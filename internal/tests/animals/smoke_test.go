package animals

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// echo is a service that accepts everything: a POST stores its body under
// a new id, a GET returns what is stored (or an empty page). The tests
// fail against it, but every helper they reach must run without crashing.
func echo() http.Handler {
	var mu sync.Mutex
	store := map[string]map[string]any{}
	n := 0
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		raw, _ := io.ReadAll(r.Body)
		body := map[string]any{}
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case "POST":
			n++
			body["id"] = fmt.Sprintf("id-%d", n)
			body["cages"] = []any{map[string]any{"id": fmt.Sprintf("cage-%d", n), "number": 1}}
			store[r.URL.Path+"/"+body["id"].(string)] = body
			w.Header().Set("Location", r.URL.Path+"/"+body["id"].(string))
			w.WriteHeader(201)
			_ = json.NewEncoder(w).Encode(body)
		case "PUT":
			if old, ok := store[r.URL.Path]; ok {
				body["id"] = old["id"]
			}
			store[r.URL.Path] = body
			_ = json.NewEncoder(w).Encode(body)
		case "DELETE":
			delete(store, r.URL.Path)
			w.WriteHeader(204)
		default:
			if v, ok := store[r.URL.Path]; ok {
				_ = json.NewEncoder(w).Encode(v)
				return
			}
			items := []any{}
			for k, v := range store {
				if strings.HasPrefix(k, r.URL.Path+"/") && !strings.Contains(k[len(r.URL.Path)+1:], "/") {
					items = append(items, v)
				}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "next_cursor": nil})
		}
	})
}

// Every test, canary and migration check of every version runs to an end
// against a service that is nothing like the kennel.
func TestEveryTestSurvivesAStrangeService(t *testing.T) {
	srv := httptest.NewServer(echo())
	defer srv.Close()
	dirs, _ := filepath.Glob("../../../specs/*/openapi.yaml")
	var prev *suite.Env
	for _, spec := range dirs {
		v := suite.MustVersion(filepath.Base(filepath.Dir(spec)))
		if !v.AtLeast("2.0.0") {
			continue
		}
		env, err := suite.NewEnv(srv.URL, spec, v)
		if err != nil {
			t.Fatal(err)
		}
		env.Workspace = t.TempDir()
		creds := `{"admin":{"username":"a","password":"password"},"staff":{"username":"s","password":"password"}}`
		_ = os.WriteFile(filepath.Join(env.Workspace, "credentials.json"), []byte(creds), 0o600)
		tests := suite.Select(v, nil)
		if c, err := suite.CanaryAt(v); err == nil {
			tests = append(tests, suite.Test{ID: "canary", Run: func(t *suite.T) { c.Check(t, c.Write(t)) }})
		}
		state := map[string]string{}
		if m, ok := suite.MigrationTo(v); ok && prev != nil {
			suite.Run(prev, []suite.Test{{ID: "before", Run: func(t *suite.T) { state = m.Before(t) }}})
			tests = append(tests, suite.Test{ID: "after", Run: func(t *suite.T) { m.After(t, state) }})
		}
		ran := suite.Run(env, tests)
		for _, r := range ran {
			for _, f := range r.Failures {
				if f.Kind == suite.KindHarness {
					t.Errorf("%s %s: %s", v, r.ID, f.Message)
				}
			}
		}
		t.Logf("%s: %d tests ran", v, len(ran))
		prev = env
		suite.Reset()
	}
}
