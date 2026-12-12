// Package compute prices the machine time a run used, next to the tokens:
// the CPU and memory its containers spent, at a cloud provider's list
// price, and what building the code in CI would cost.
//
// The rates live in compute.json with their source and date, like the
// model prices in the parent package.
package compute

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

// Rates are the list prices compute is priced at.
type Rates struct {
	AsOf  string `json:"as_of"`
	Cloud Cloud  `json:"cloud"`
	CI    CI     `json:"ci"`
	// Agents is how many agents developing at once the page projects to.
	Agents int `json:"agents"`
}

// Cloud is a per-second-billed container service, priced per vCPU-hour
// and per GB-hour of memory.
type Cloud struct {
	Name     string  `json:"name"`
	Source   string  `json:"source"`
	VCPUHour float64 `json:"vcpu_hour"`
	GBHour   float64 `json:"gb_hour"`
}

// CI is a hosted CI runner billed per wall minute. Builds is how many
// builds the page projects the cost of.
type CI struct {
	Name      string  `json:"name"`
	Source    string  `json:"source"`
	PerMinute float64 `json:"per_minute"`
	Cores     int     `json:"cores"`
	Builds    int     `json:"builds"`
}

//go:embed compute.json
var raw []byte

// Current are the rates in compute.json.
var Current = load()

func load() Rates {
	var r Rates
	if err := json.Unmarshal(raw, &r); err != nil {
		panic(fmt.Sprintf("compute.json: %v", err))
	}
	if r.Cloud.VCPUHour <= 0 || r.CI.PerMinute <= 0 || r.CI.Cores <= 0 || r.CI.Builds <= 0 || r.Agents <= 0 {
		panic("compute.json: every rate must be above zero")
	}
	return r
}

// Cost prices CPU-seconds and memory GiB-seconds at the cloud rate. A GiB
// is priced as a GB: the 7% between them is well inside what the price of
// a CPU-second varies by between providers.
func (r Rates) Cost(cpuSeconds, memGiBSeconds float64) float64 {
	return cpuSeconds/3600*r.Cloud.VCPUHour + memGiBSeconds/3600*r.Cloud.GBHour
}

// CIBuild prices one build that used cpuSeconds of CPU on the CI runner.
// The runner bills wall minutes, and a build can't finish faster than its
// CPU time spread over every core, so this is the least it would cost.
func (r Rates) CIBuild(cpuSeconds float64) float64 {
	return cpuSeconds / float64(r.CI.Cores) / 60 * r.CI.PerMinute
}
