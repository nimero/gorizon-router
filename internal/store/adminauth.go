package store

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"gorizon-router/internal/adminauth"
)

// LoadAdminAuth reads the bcrypt hash, JWT secret and session generation; a
// missing hash or secret disables login.
func LoadAdminAuth(ctx context.Context, conn *sql.DB) (*adminauth.Auth, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT key, value FROM settings
		WHERE key IN ('admin_password_hash', 'admin_jwt_secret', 'admin_session_epoch')
	`)
	if err != nil {
		return nil, fmt.Errorf("store: read admin auth settings: %w", err)
	}
	defer rows.Close()

	values := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, fmt.Errorf("store: scan admin setting: %w", err)
		}
		values[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: iterate admin settings: %w", err)
	}

	hash, secret := values["admin_password_hash"], values["admin_jwt_secret"]
	if secret == "" {
		return nil, nil
	}
	plainSecret, err := openSecret(secret)
	if err != nil {
		return nil, fmt.Errorf("store: decrypt admin jwt secret: %w", err)
	}
	var digest []byte
	if hash != "" {
		digest = []byte(hash)
	}
	auth := adminauth.New(digest, []byte(plainSecret), 0, time.Now)
	if epoch, err := strconv.ParseInt(values["admin_session_epoch"], 10, 64); err == nil && epoch > 0 {
		auth.SetSessionVersion(epoch)
	}
	return auth, nil
}

// DefaultCredentialPoll is how often a running server looks for a password
// replaced by the reset-admin-password command in another process.
const DefaultCredentialPoll = 10 * time.Second

// WatchAdminCredentials follows the persisted session epoch. When it grows, the
// server swaps in the new hash and every session issued with the old one stops
// verifying, so a leaked password cannot keep working until a restart.
func WatchAdminCredentials(ctx context.Context, conn *sql.DB, auth *adminauth.Auth, interval time.Duration) {
	if conn == nil || auth == nil {
		return
	}
	if interval <= 0 {
		interval = DefaultCredentialPoll
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ReloadAdminCredentials(ctx, conn, auth)
		}
	}
}

// ReloadAdminCredentials applies a newer epoch and hash if another process
// wrote one. A failed read leaves the running credentials untouched.
func ReloadAdminCredentials(ctx context.Context, conn *sql.DB, auth *adminauth.Auth) {
	if conn == nil || auth == nil {
		return
	}
	raw, err := GetSetting(ctx, conn, "admin_session_epoch")
	if err != nil {
		slog.Warn("store: read admin session epoch", "error", err)
		return
	}
	epoch, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || epoch <= auth.SessionVersion() {
		return
	}
	hash, err := GetSetting(ctx, conn, "admin_password_hash")
	if err != nil {
		slog.Warn("store: read admin password hash", "error", err)
		return
	}
	if hash == "" {
		slog.Warn("store: admin session epoch advanced without a password hash", "epoch", epoch)
		return
	}
	auth.SetPasswordHash([]byte(hash))
	auth.SetSessionVersion(epoch)
	slog.Info("store: reloaded admin credentials written by another process", "epoch", epoch)
}
