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

// Open opens (creating if needed) a SQLite database configured for the
// Gorizon write pattern:
//
//   - WAL journaling, so readers never block the single writer;
//   - NORMAL synchronous mode, durable enough against process crashes
//     without paying a full fsync per commit;
//   - a 5 second busy timeout against SQLITE_BUSY under concurrent writers;
//   - foreign keys enforced on every pooled connection.
//
// The pragmas travel in the DSN, so every connection taken from the pool
// receives them, not just the first one. journal_mode is persistent, the
// rest is per connection, which is exactly what the DSN approach provides.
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
		"&_pragma=foreign_keys(ON)"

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
