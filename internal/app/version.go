// Package app holds what every command shares.
package app

import (
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd/version"
)

// Version is the version of this build without a leading v, as run.json,
// the leaderboard and the page header record it. A build of a tagged
// commit is that tag (1.0.1). Past a tag the Go toolchain only records a
// pseudo-version (1.0.2-0.20261212083629-af66a8dc38f0, or 0.0.0-… in a
// clone without tags), which names a release that does not exist; there
// version.BuildVersion wins, which 'make build' sets from git describe
// (1.0.1-7-gaf66a8d: seven commits past v1.0.1). Without either it is
// "0.0.0-dev" ('go run', 'go test').
var Version = fromBuild(debug.ReadBuildInfo())

// pseudo matches the tail of a Go pseudo-version: a 14-digit UTC time and a
// 12-character commit hash, optionally followed by +dirty.
var pseudo = regexp.MustCompile(`\d{14}-[0-9a-f]{12}(\+dirty)?$`)

func fromBuild(info *debug.BuildInfo, ok bool) string {
	v := version.BuildVersion
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		if v == "" || !pseudo.MatchString(info.Main.Version) {
			v = info.Main.Version
		}
	}
	if v == "" {
		return "0.0.0-dev"
	}
	return strings.TrimPrefix(v, "v")
}
