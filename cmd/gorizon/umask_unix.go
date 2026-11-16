//go:build !windows

package main

import "syscall"

// setUmask keeps new database, WAL and SHM files private to the service user.
func setUmask() {
	syscall.Umask(0o077)
}
