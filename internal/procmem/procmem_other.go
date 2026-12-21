//go:build !linux && !windows

// Package procmem reports the memory the running process holds.
package procmem

// Resident is not available without cgo on this platform.
func Resident() (uint64, bool) { return 0, false }
