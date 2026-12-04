// Package app holds what every command shares.
package app

import (
	"runtime/debug"
	"strings"

	"github.com/baalimago/go_away_boilerplate/pkg/cmd/version"
)

// Version is the version of this build without a leading v, as run.json and
// the leaderboard record it. It follows go_away_boilerplate's version
// command: what the Go toolchain recorded from git (the most recent tag,
// "+dirty" with uncommitted changes), else version.BuildVersion, which
// 'make build' sets, else "0.0.0-dev" ('go run', 'go test').
var Version = fromBuild(debug.ReadBuildInfo())

func fromBuild(info *debug.BuildInfo, ok bool) string {
	v := version.BuildVersion
	if ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		v = info.Main.Version
	}
	if v == "" {
		return "0.0.0-dev"
	}
	return strings.TrimPrefix(v, "v")
}
