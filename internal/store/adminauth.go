package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"gorizon-router/internal/adminauth"
)

// LoadAdminAuth reads settings["admin_password_hash"] (bcrypt),
// settings["admin_jwt_secret"], and the persisted session generation. Missing
// hash or secret disables admin login.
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
	if hash == "" || secret == "" {
		return nil, nil
	}
	plainSecret, err := openSecret(secret)
	if err != nil {
		return nil, fmt.Errorf("store: decrypt admin jwt secret: %w", err)
	}
	auth := adminauth.New([]byte(hash), []byte(plainSecret), 0, time.Now)
	if epoch, err := strconv.ParseInt(values["admin_session_epoch"], 10, 64); err == nil && epoch > 0 {
		auth.SetSessionVersion(epoch)
	}
	return auth, nil
}
