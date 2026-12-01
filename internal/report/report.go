// Package report turns results directories into things to look at: CSV
// tables for notebooks and spreadsheets, and one self-contained HTML page
// with charts that compare runs, coloured by language.
package report

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baalimago/product-story-testsuite/internal/analysis"
	"github.com/baalimago/product-story-testsuite/internal/results"
)

// Data is every run loaded.
type Data struct {
	Runs  []results.Run
	Steps []results.Step
	// Analysis of each run's workspace and agent logs, by run name; empty
	// for a run without its workspace.
	Analysis map[string]analysis.Run
}

// Load reads results directories. A directory without run.json is searched
// one level down, so `psts report results` takes every run in results/.
func Load(dirs []string) (Data, error) {
	d := Data{Analysis: map[string]analysis.Run{}}
	var expanded []string
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, "run.json")); err == nil {
			expanded = append(expanded, dir)
			continue
		}
		subs, _ := filepath.Glob(filepath.Join(dir, "*", "run.json"))
		if len(subs) == 0 {
			return d, fmt.Errorf("%s: no run.json here or one level down", dir)
		}
		for _, s := range subs {
			expanded = append(expanded, filepath.Dir(s))
		}
	}
	for _, dir := range expanded {
		run, steps, err := results.Load(dir)
		if err != nil {
			return d, err
		}
		var vs []string
		for _, v := range run.Versions {
			vs = append(vs, v.Version)
		}
		a, err := analysis.Load(context.Background(), dir, vs)
		if err != nil {
			return d, fmt.Errorf("analysing %s: %w", dir, err)
		}
		d.Runs = append(d.Runs, run)
		d.Steps = append(d.Steps, steps...)
		d.Analysis[run.Run] = a
	}
	sort.SliceStable(d.Runs, func(i, j int) bool {
		a, b := d.Runs[i], d.Runs[j]
		if a.Language != b.Language {
			return a.Language < b.Language
		}
		return a.Started.Before(b.Started)
	})
	return d, nil
}

// WriteCSVs writes runs.csv, versions.csv, steps.csv and bench.csv into dir.
func WriteCSVs(dir string, d Data) error {
	var versions []versionRow
	for _, r := range d.Runs {
		for _, v := range r.Versions {
			versions = append(versions, versionRow{r.Run, r.Language, r.Harness, r.Model, v})
		}
	}
	var benches []benchRow
	for _, r := range d.Runs {
		for _, v := range r.Versions {
			for _, b := range v.Bench {
				benches = append(benches, benchRow{r.Run, r.Language, r.Harness, r.Model, v.Version, b})
			}
		}
	}
	var codes []codeRow
	for _, r := range d.Runs {
		for _, v := range d.Analysis[r.Run].Versions {
			codes = append(codes, codeRow{r.Run, r.Language, r.Harness, r.Model, v})
		}
	}
	groupRows, sims := groupTables(d)
	for name, rows := range map[string]any{"runs.csv": d.Runs, "versions.csv": versions, "steps.csv": d.Steps, "bench.csv": benches,
		"code.csv": codes, "groups.csv": groupRows, "similarity.csv": sims} {
		if reflect.ValueOf(rows).Len() == 0 {
			continue
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		err = writeCSV(f, rows)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

type versionRow struct {
	Run      string `json:"run"`
	Language string `json:"language"`
	Harness  string `json:"harness"`
	Model    string `json:"model"`
	results.Version
}

type benchRow struct {
	Run      string `json:"run"`
	Language string `json:"language"`
	Harness  string `json:"harness"`
	Model    string `json:"model"`
	Version  string `json:"version"`
	results.Bench
}

type codeRow struct {
	Run      string `json:"run"`
	Language string `json:"language"`
	Harness  string `json:"harness"`
	Model    string `json:"model"`
	analysis.Version
}

// groupRow is one metric of one group, summarised over its runs.
type groupRow struct {
	Group  string  `json:"group"`
	Metric string  `json:"metric"`
	Runs   int     `json:"runs"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	SD     float64 `json:"sd"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

type simRow struct {
	Group      string  `json:"group"`
	Version    string  `json:"version"`
	RunA       string  `json:"run_a"`
	RunB       string  `json:"run_b"`
	Similarity float64 `json:"similarity"`
}

func groupTables(d Data) ([]groupRow, []simRow) {
	versions := allVersions(d.Runs)
	newest := ""
	if len(versions) > 0 {
		newest = versions[len(versions)-1]
	}
	var gs []groupRow
	var ss []simRow
	for _, g := range Groups(d) {
		var rs []run
		for _, r := range g.Runs {
			rs = append(rs, run{Run: r, A: d.Analysis[r.Run]})
		}
		for _, m := range runMetrics(scenarios(d.Runs), newest) {
			st := stat(values(rs, m.Value))
			gs = append(gs, groupRow{g.Name, m.Title, st.N, st.Mean, st.Median, st.SD, st.Min, st.Max})
		}
		for _, v := range versions {
			_, m := similarity(rs, v)
			for i := range m {
				for j := i + 1; j < len(m); j++ {
					if !math.IsNaN(m[i][j]) {
						ss = append(ss, simRow{g.Name, v, rs[i].Run.Run, rs[j].Run.Run, m[i][j]})
					}
				}
			}
		}
	}
	return gs, ss
}

// writeCSV writes a slice of structs, one column per scalar json field;
// embedded structs are flattened, maps and slices are left out.
func writeCSV(w io.Writer, rows any) error {
	v := reflect.ValueOf(rows)
	if v.Len() == 0 {
		return nil
	}
	cw := csv.NewWriter(w)
	var header []string
	fields(v.Index(0), func(name string, _ reflect.Value) { header = append(header, name) })
	if err := cw.Write(header); err != nil {
		return err
	}
	for i := 0; i < v.Len(); i++ {
		var rec []string
		fields(v.Index(i), func(_ string, f reflect.Value) { rec = append(rec, cell(f)) })
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func fields(v reflect.Value, fn func(string, reflect.Value)) {
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f, sf := v.Field(i), t.Field(i)
		if sf.Anonymous && f.Kind() == reflect.Struct {
			fields(f, fn)
			continue
		}
		name, _, _ := strings.Cut(sf.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			continue
		}
		switch f.Kind() {
		case reflect.Map, reflect.Slice:
			continue
		}
		fn(name, f)
	}
}

func cell(f reflect.Value) string {
	if t, ok := f.Interface().(time.Time); ok {
		if t.IsZero() {
			return ""
		}
		return t.UTC().Format(time.RFC3339)
	}
	switch f.Kind() {
	case reflect.Float64:
		if math.IsNaN(f.Float()) {
			return ""
		}
		return strconv.FormatFloat(f.Float(), 'f', -1, 64)
	}
	return fmt.Sprint(f.Interface())
}
