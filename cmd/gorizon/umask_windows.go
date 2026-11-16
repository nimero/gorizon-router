//go:build windows

package main

// setUmask is a no-op on Windows; file access is governed by ACLs.
func setUmask() {}
