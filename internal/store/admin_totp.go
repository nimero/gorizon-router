package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// AdminTOTPSetting holds the sealed second factor of the admin login.
const AdminTOTPSetting = "admin_totp"

// AdminTOTP is the second factor: the shared secret, the last accepted time
// step and the hashes of the unused recovery codes.
type AdminTOTP struct {
	Secret   string   `json:"secret"`
	LastStep int64    `json:"last_step"`
	Recovery []string `json:"recovery"`
}

// LoadAdminTOTP returns the second factor and its stored form, or a nil state
// when it is off. A value that cannot be opened is an error, never "off".
func LoadAdminTOTP(ctx context.Context, conn *sql.DB) (*AdminTOTP, string, error) {
	var stored string
	err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, AdminTOTPSetting).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("store: read admin totp: %w", err)
	}
	plain, err := openSecret(stored)
	if err != nil {
		return nil, "", fmt.Errorf("store: decrypt admin totp: %w", err)
	}
	state := &AdminTOTP{}
	if err := json.Unmarshal([]byte(plain), state); err != nil {
		return nil, "", fmt.Errorf("store: decode admin totp: %w", err)
	}
	if state.Secret == "" {
		return nil, "", errors.New("store: admin totp has no secret")
	}
	return state, stored, nil
}

func sealAdminTOTP(state AdminTOTP) (string, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return "", fmt.Errorf("store: encode admin totp: %w", err)
	}
	sealed, err := sealSecret(string(raw))
	if err != nil {
		return "", fmt.Errorf("store: encrypt admin totp: %w", err)
	}
	return sealed, nil
}

// SwapAdminTOTP replaces the state only if it still has the stored form that
// was read, so two logins cannot both consume one code.
func SwapAdminTOTP(ctx context.Context, conn *sql.DB, previous string, state AdminTOTP) (bool, error) {
	sealed, err := sealAdminTOTP(state)
	if err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, `UPDATE settings SET value = ? WHERE key = ? AND value = ?`,
		sealed, AdminTOTPSetting, previous)
	if err != nil {
		return false, fmt.Errorf("store: update admin totp: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update admin totp: %w", err)
	}
	return rows == 1, nil
}

// EnableAdminTOTP stores the second factor and the session epoch together, so
// sessions opened with the password alone end exactly when it takes effect.
func EnableAdminTOTP(ctx context.Context, conn *sql.DB, state AdminTOTP, epoch string) error {
	sealed, err := sealAdminTOTP(state)
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin admin totp: %w", err)
	}
	defer tx.Rollback()
	for _, row := range [][2]string{
		{AdminTOTPSetting, sealed},
		{"admin_session_epoch", epoch},
	} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO settings (key, value) VALUES (?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value
		`, row[0], row[1]); err != nil {
			return fmt.Errorf("store: save admin totp: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit admin totp: %w", err)
	}
	return nil
}

// DisableAdminTOTP removes the second factor and reports whether it was on.
func DisableAdminTOTP(ctx context.Context, conn *sql.DB) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, AdminTOTPSetting)
	if err != nil {
		return false, fmt.Errorf("store: delete admin totp: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete admin totp: %w", err)
	}
	return rows > 0, nil
}
