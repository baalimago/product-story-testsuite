package app

import (
	"runtime/debug"
	"testing"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd/version"
)

func TestFromBuild(t *testing.T) {
	for _, tc := range []struct {
		name, main, build, want string
		ok                      bool
	}{
		{"tagged commit", "v1.0.1", "v1.0.1", "1.0.1", true},
		{"tagged commit without ldflags", "v1.0.1", "", "1.0.1", true},
		{"past a tag: git describe wins", "v1.0.2-0.20261212083629-af66a8dc38f0", "v1.0.1-7-gaf66a8d", "1.0.1-7-gaf66a8d", true},
		{"no tags: git describe wins", "v0.0.0-20261212083629-af66a8dc38f0", "v1.0.1-7-gaf66a8d", "1.0.1-7-gaf66a8d", true},
		{"dirty pseudo-version", "v1.0.2-0.20261212083629-af66a8dc38f0+dirty", "v1.0.1-7-gaf66a8d-dirty", "1.0.1-7-gaf66a8d-dirty", true},
		{"pseudo-version without ldflags", "v0.0.0-20261212083629-af66a8dc38f0", "", "0.0.0-20261212083629-af66a8dc38f0", true},
		{"devel with ldflags", "(devel)", "v1.0.1", "1.0.1", true},
		{"nothing", "(devel)", "", "0.0.0-dev", true},
		{"no build info", "", "", "0.0.0-dev", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := version.BuildVersion
			t.Cleanup(func() { version.BuildVersion = old })
			version.BuildVersion = tc.build
			info := &debug.BuildInfo{Main: debug.Module{Version: tc.main}}
			if got := fromBuild(info, tc.ok); got != tc.want {
				t.Errorf("fromBuild(%q) with BuildVersion %q = %q, want %q", tc.main, tc.build, got, tc.want)
			}
		})
	}
}
