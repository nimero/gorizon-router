package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorizon-router/internal/adminauth"
)

// LoadAdminAuth reads settings["admin_password_hash"] (bcrypt) and
// settings["admin_jwt_secret"]. Missing either disables admin login.
func LoadAdminAuth(ctx context.Context, conn *sql.DB) (*adminauth.Auth, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT key, value FROM settings
		WHERE key IN ('admin_password_hash', 'admin_jwt_secret')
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
	return adminauth.New([]byte(hash), []byte(secret), 0, time.Now), nil
}
