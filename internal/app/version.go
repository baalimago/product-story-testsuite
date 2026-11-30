// Package app holds what every command shares.
package app

// Version is the release version. The linker injects it through -X
// github.com/baalimago/product-story-testsuite/internal/app.Version.
var Version = "0.1.0-dev"

// VersionLine is the one line 'psts version' prints.
func VersionLine() string { return "psts " + Version }
