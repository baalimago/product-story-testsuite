// Package speclint checks the spec series, from go test: each spec must be valid OpenAPI
// and follow the suite's conventions (docs/CONVENTIONS.md).
package speclint

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/getkin/kin-openapi/openapi3"
)

// Result is the outcome for one version.
type Result struct {
	Version  string
	Problems []string
}

// Dir lints every <dir>/<version>/openapi.yaml, in version order.
func Dir(ctx context.Context, dir string) ([]Result, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var versions []string
	for _, e := range entries {
		if e.IsDir() {
			versions = append(versions, e.Name())
		}
	}
	if len(versions) == 0 {
		return nil, fmt.Errorf("no version folders in %s", dir)
	}
	sort.Slice(versions, func(i, j int) bool { return less(versions[i], versions[j]) })
	out := make([]Result, 0, len(versions))
	for _, v := range versions {
		out = append(out, Result{Version: v, Problems: File(ctx, filepath.Join(dir, v), v)})
	}
	return out, nil
}

// File lints one version folder.
func File(ctx context.Context, folder, version string) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	if _, err := os.Stat(filepath.Join(folder, "CHANGES.md")); err != nil {
		add("CHANGES.md is missing")
	}
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile(filepath.Join(folder, "openapi.yaml"))
	if err != nil {
		add("openapi.yaml does not load: %v", err)
		return problems
	}
	if err := doc.Validate(ctx); err != nil {
		add("not valid OpenAPI: %v", err)
	}
	if doc.Info == nil || doc.Info.Version != version {
		got := ""
		if doc.Info != nil {
			got = doc.Info.Version
		}
		add("info.version is %q, but the folder is %s", got, version)
	}
	tags := map[string]bool{}
	for _, t := range doc.Tags {
		tags[t.Name] = true
		if t.Description == "" {
			add("tag %q has no description", t.Name)
		}
	}
	opIDs := map[string]string{}
	for _, path := range doc.Paths.InMatchingOrder() {
		for method, op := range doc.Paths.Value(path).Operations() {
			where := method + " " + path
			switch prev, dup := opIDs[op.OperationID]; {
			case op.OperationID == "":
				add("%s has no operationId", where)
			case dup:
				add("%s reuses operationId %q from %s", where, op.OperationID, prev)
			default:
				opIDs[op.OperationID] = where
			}
			if op.Summary == "" {
				add("%s has no summary", where)
			}
			if op.Responses == nil || op.Responses.Len() == 0 {
				add("%s documents no response", where)
			}
			for _, t := range op.Tags {
				if !tags[t] {
					add("%s uses tag %q, which is not declared", where, t)
				}
			}
		}
	}
	sort.Strings(problems)
	return problems
}

// less orders semantic versions numerically; anything unparsable sorts by name.
func less(a, b string) bool {
	var x, y [3]int
	_, e1 := fmt.Sscanf(a, "%d.%d.%d", &x[0], &x[1], &x[2])
	_, e2 := fmt.Sscanf(b, "%d.%d.%d", &y[0], &y[1], &y[2])
	if e1 != nil || e2 != nil {
		return a < b
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return false
}
