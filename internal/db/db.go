// Package db owns the SQLite boundary: connection settings, pragmas and
// migrations. Nothing else in Gorizon opens a database handle or writes raw
// SQL schema.
package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// Open opens a SQLite database with WAL, a 5 s busy timeout, NORMAL
// synchronous and foreign keys. The pragmas sit in the DSN, so every pooled
// connection gets them.
func Open(path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("db: empty database path")
	}
	u := url.URL{
		Scheme: "file",
		Path:   "/" + filepath.ToSlash(path), // file:///C:/... on Windows
	}
	u.RawQuery = "_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(ON)" +
		"&_pragma=secure_delete(ON)"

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
