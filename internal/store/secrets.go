package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"gorizon-router/internal/secretbox"
)

// CanarySetting stores the encrypted marker that proves a master key matches
// the database it is used with.
const CanarySetting = "master_key_canary"

const canaryPlaintext = "gorizon-master-key-canary:v1"

var secretBox *secretbox.Box

// SetSecretBox installs the process-wide master key once at startup. Tests
// without encryption leave it nil and values stay plaintext.
func SetSecretBox(box *secretbox.Box) { secretBox = box }

// HasSecretBox reports whether writes are being encrypted.
func HasSecretBox() bool { return secretBox != nil }

func sealSecret(plain string) (string, error) {
	if secretBox == nil {
		return plain, nil
	}
	return secretBox.Seal(plain)
}

func openSecret(stored string) (string, error) {
	if !secretbox.IsSealed(stored) {
		return stored, nil
	}
	if secretBox == nil {
		return "", errors.New("store: encrypted secret found but no master key is configured")
	}
	return secretBox.Open(stored)
}

// SealAdminJWTSecret encrypts the admin token signing key for storage.
func SealAdminJWTSecret(plain string) (string, error) { return sealSecret(plain) }

// OpenAdminJWTSecret decrypts the admin token signing key. A legacy plaintext
// value is returned unchanged until the next bootstrap rewrites it.
func OpenAdminJWTSecret(stored string) (string, error) { return openSecret(stored) }

// EnsureMasterKeyCanary creates the canary on a fresh database and verifies it
// on every later start, so a wrong key fails before any row is rewritten.
func EnsureMasterKeyCanary(ctx context.Context, conn *sql.DB, box *secretbox.Box) error {
	stored, err := GetSetting(ctx, conn, CanarySetting)
	if err != nil {
		return fmt.Errorf("store: read master key canary: %w", err)
	}
	if stored == "" {
		sealed, err := box.Seal(canaryPlaintext)
		if err != nil {
			return fmt.Errorf("store: seal master key canary: %w", err)
		}
		return SetSetting(ctx, conn, CanarySetting, sealed)
	}
	plain, err := box.Open(stored)
	if err != nil {
		return secretbox.ErrWrongKey
	}
	if plain != canaryPlaintext {
		return secretbox.ErrWrongKey
	}
	return nil
}

// EncryptLegacySecrets rewrites plaintext credentials left by versions before
// encryption. It is idempotent: sealed values are skipped.
func EncryptLegacySecrets(ctx context.Context, conn *sql.DB, box *secretbox.Box) (int, error) {
	targets := []struct {
		table  string
		column string
		query  string
	}{
		{"provider_keys", "api_key_or_token", `
			SELECT id, api_key_or_token FROM provider_keys
			WHERE api_key_or_token <> '' AND api_key_or_token NOT LIKE 'enc:v1:%'
		`},
		{"proxies", "url", `
			SELECT id, url FROM proxies
			WHERE url <> '' AND url NOT LIKE 'enc:v1:%'
		`},
		{"providers", "custom_headers_json", `
			SELECT id, custom_headers_json FROM providers
			WHERE custom_headers_json IS NOT NULL AND custom_headers_json <> ''
			  AND custom_headers_json NOT LIKE 'enc:v1:%'
		`},
	}

	total := 0
	for _, target := range targets {
		count, err := encryptColumn(ctx, conn, box, target.table, target.column, target.query)
		if err != nil {
			return total, err
		}
		total += count
	}
	return total, nil
}

// ScrubPlaintextSecrets removes historical plaintext after the encryption
// migration. SQLite keeps old pages in the WAL and free pages, so checkpoint
// plus VACUUM deletes them.
func ScrubPlaintextSecrets(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("store: checkpoint before scrub: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `VACUUM`); err != nil {
		return fmt.Errorf("store: vacuum after encryption: %w", err)
	}
	if _, err := conn.ExecContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		return fmt.Errorf("store: checkpoint after scrub: %w", err)
	}
	return nil
}

func secretUpdateSQL(table, column string) (string, error) {
	switch table + "." + column {
	case "provider_keys.api_key_or_token":
		return `UPDATE provider_keys SET api_key_or_token = ? WHERE id = ?`, nil
	case "proxies.url":
		return `UPDATE proxies SET url = ? WHERE id = ?`, nil
	case "providers.custom_headers_json":
		return `UPDATE providers SET custom_headers_json = ? WHERE id = ?`, nil
	default:
		return "", fmt.Errorf("store: unsupported secret target %s.%s", table, column)
	}
}

func encryptColumn(ctx context.Context, conn *sql.DB, box *secretbox.Box, table, column, query string) (int, error) {
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("store: read plaintext %s.%s: %w", table, column, err)
	}
	type row struct {
		id    int64
		value string
	}
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.value); err != nil {
			rows.Close()
			return 0, fmt.Errorf("store: scan %s.%s: %w", table, column, err)
		}
		pending = append(pending, r)
	}
	closedErr := rows.Err()
	rows.Close()
	if closedErr != nil {
		return 0, fmt.Errorf("store: iterate %s.%s: %w", table, column, closedErr)
	}
	if len(pending) == 0 {
		return 0, nil
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: begin %s migration: %w", table, err)
	}
	defer tx.Rollback()
	updateSQL, err := secretUpdateSQL(table, column)
	if err != nil {
		return 0, err
	}
	stmt, err := tx.PrepareContext(ctx, updateSQL)
	if err != nil {
		return 0, fmt.Errorf("store: prepare %s migration: %w", table, err)
	}
	defer stmt.Close()

	for _, r := range pending {
		sealed, err := box.Seal(r.value)
		if err != nil {
			return 0, err
		}
		if _, err := stmt.ExecContext(ctx, sealed, r.id); err != nil {
			return 0, fmt.Errorf("store: update %s.%s: %w", table, column, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: commit %s migration: %w", table, err)
	}
	return len(pending), nil
}
