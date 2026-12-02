// Package buildinfo carries version data injected at build time.
package buildinfo

import "runtime"

var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// String renders a single-line version description.
func String(binary string) string {
	return binary + " " + Version + " commit=" + Commit + " built=" + BuildTime +
		" platform=" + runtime.GOOS + "/" + runtime.GOARCH
}
