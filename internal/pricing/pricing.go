// Package pricing holds list prices per model, for harnesses that don't
// report what a run cost: psts prices the tokens the meter counted.
//
// Prices live in one JSON file per provider next to this file, so adding a
// provider or model touches nothing else. A price is looked up by exact
// model id, else by the longest id the model starts with
// ("gpt-5.5-2026-10-01" is priced as "gpt-5.5"), else by the same after any
// "provider/" prefix.
package pricing

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Price is USD per million tokens.
type Price struct {
	Input      float64 `json:"input"`
	Output     float64 `json:"output"`
	CacheWrite float64 `json:"cache_write"`
	CacheRead  float64 `json:"cache_read"`
}

// Cost prices a token count.
func (p Price) Cost(input, output, cacheWrite, cacheRead int64) float64 {
	return (float64(input)*p.Input + float64(output)*p.Output +
		float64(cacheWrite)*p.CacheWrite + float64(cacheRead)*p.CacheRead) / 1e6
}

type file struct {
	Provider string           `json:"provider"`
	AsOf     string           `json:"as_of"`
	Source   string           `json:"source"`
	Models   map[string]Price `json:"models"`
	// Hosts are the provider's API hosts, and Frontier its current top
	// models: what the leaderboard's cost estimate asks about.
	Hosts    []string `json:"hosts"`
	Frontier []string `json:"frontier"`
}

// frontier maps an API host to the provider's frontier models.
var frontier = map[string][]string{}

//go:embed *.json
var files embed.FS

var table = load()

// Frontier returns the frontier models of the provider behind an API URL,
// in the order its price file lists them.
func Frontier(upstream string) []string {
	u, err := url.Parse(upstream)
	if err != nil {
		return nil
	}
	return frontier[u.Hostname()]
}

// Estimate prices a token count measured on a provider that bills cache
// writes for a model whose provider may not: there they cost as input.
func (p Price) Estimate(input, output, cacheWrite, cacheRead int64) float64 {
	if p.CacheWrite == 0 {
		p.CacheWrite = p.Input
	}
	return p.Cost(input, output, cacheWrite, cacheRead)
}

func load() map[string]Price {
	out := map[string]Price{}
	entries, err := files.ReadDir(".")
	if err != nil {
		panic(err)
	}
	for _, e := range entries {
		b, err := files.ReadFile(e.Name())
		if err != nil {
			panic(err)
		}
		var f file
		if err := json.Unmarshal(b, &f); err != nil {
			panic(fmt.Sprintf("pricing %s: %v", e.Name(), err))
		}
		for _, m := range f.Frontier {
			if _, ok := f.Models[m]; !ok {
				panic(fmt.Sprintf("pricing %s: frontier model %s has no price", e.Name(), m))
			}
		}
		for _, h := range f.Hosts {
			frontier[h] = f.Frontier
		}
		for m, p := range f.Models {
			if _, dup := out[m]; dup {
				panic(fmt.Sprintf("pricing %s: %s priced twice", e.Name(), m))
			}
			out[m] = p
		}
	}
	return out
}

// Lookup returns the list price of model.
func Lookup(model string) (Price, bool) {
	if p, ok := lookup(model); ok {
		return p, true
	}
	if i := strings.LastIndexByte(model, '/'); i >= 0 {
		return lookup(model[i+1:])
	}
	return Price{}, false
}

func lookup(model string) (Price, bool) {
	if p, ok := table[model]; ok {
		return p, true
	}
	best := ""
	for m := range table {
		if strings.HasPrefix(model, m) && len(m) > len(best) {
			best = m
		}
	}
	if best == "" {
		return Price{}, false
	}
	return table[best], true
}
