// Package buildinfo carries version metadata injected at build time.
package buildinfo

// These values are overridden with -ldflags at release time.
var (
	Version = "0.1.0-dev"
	Commit  = "unknown"
	Date    = "unknown"
)
