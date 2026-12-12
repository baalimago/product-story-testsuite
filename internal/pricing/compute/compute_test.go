package compute

import (
	"math"
	"testing"
)

func TestRates(t *testing.T) {
	r := Rates{Cloud: Cloud{VCPUHour: 0.04, GBHour: 0.004}, CI: CI{PerMinute: 0.006, Cores: 2, Builds: 1000}}
	if got := r.Cost(3600, 7200); math.Abs(got-0.048) > 1e-12 {
		t.Errorf("Cost = %v, want 0.048", got)
	}
	// 240 CPU-seconds on 2 cores is at least 2 minutes.
	if got := r.CIBuild(240); math.Abs(got-0.012) > 1e-12 {
		t.Errorf("CIBuild = %v, want 0.012", got)
	}
	if Current.Cloud.Source == "" || Current.CI.Source == "" || Current.AsOf == "" {
		t.Error("compute.json must name its sources and date")
	}
}
