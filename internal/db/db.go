// Package db owns the SQLite boundary: connection settings, pragmas and
// migrations. Nothing else in Gorizon opens a database handle or writes raw
// SQL schema.
package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// Open opens a SQLite database with WAL, a 5 s busy timeout, NORMAL
// synchronous and foreign keys. The pragmas sit in the DSN, so every pooled
// connection gets them.
func Open(path string) (*sql.DB, error) {
	return open(path, "")
}

// OpenWrite opens the dedicated write pool: one connection, and every
// transaction starts with BEGIN IMMEDIATE so read-then-write sequences cannot
// race another writer.
func OpenWrite(path string) (*sql.DB, error) {
	handle, err := open(path, "&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	handle.SetMaxOpenConns(1)
	handle.SetMaxIdleConns(1)
	return handle, nil
}

func open(path, extra string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("db: empty database path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("db: resolve %q: %w", path, err)
	}
	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash // file:///C:/... on Windows
	}
	u := url.URL{
		Scheme: "file",
		Path:   slash,
	}
	u.RawQuery = "_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=secure_delete(ON)" + extra

	handle, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("db: open %q: %w", path, err)
	}
	if err := handle.Ping(); err != nil {
		handle.Close()
		return nil, fmt.Errorf("db: ping %q: %w", path, err)
	}
	return handle, nil
}
