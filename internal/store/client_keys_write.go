package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"gorizon-router/internal/domain"
)

// ClientKeyInput is one virtual key from the issue/edit drawer.
type ClientKeyInput struct {
	Name          string
	KeyHash       string // set on create only
	KeyPrefix     string // set on create only
	AllowedModels []string
	AllowedIPs    []string // IPs and CIDRs; empty allows every address
	RPMLimit      int64
	RPDLimit      int64
	TPMLimit      int64
	BudgetLimit   float64
	ResetPeriod   domain.ResetPeriod
	CacheEnabled  bool
	Active        bool
	ExpiresAt     int64 // Unix seconds; 0 never expires
}

// ClientKeyUpdate edits a key; a nil field keeps its stored value, so a partial
// PUT cannot widen or revoke access by accident.
type ClientKeyUpdate struct {
	Name          string
	AllowedModels *[]string
	AllowedIPs    *[]string
	RPMLimit      *int64
	RPDLimit      *int64
	TPMLimit      *int64
	BudgetLimit   *float64
	ResetPeriod   *domain.ResetPeriod
	CacheEnabled  *bool
	Active        *bool
	ExpiresAt     *int64
}

func allowedModelsJSON(models []string) (any, error) {
	if len(models) == 0 {
		return nil, nil
	}
	cleaned := make([]string, 0, len(models))
	for _, model := range models {
		if model = strings.TrimSpace(model); model != "" {
			cleaned = append(cleaned, model)
		}
	}
	if len(cleaned) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return nil, fmt.Errorf("store: encode allowed models: %w", err)
	}
	return string(raw), nil
}

func allowedIPsJSON(list []string) (any, error) {
	cleaned := make([]string, 0, len(list))
	for _, raw := range list {
		if value := strings.TrimSpace(raw); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	if len(cleaned) == 0 {
		return nil, nil
	}
	// Parse once here so a typo is rejected before it reaches the database.
	if _, err := domain.ParseIPACL(cleaned); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return nil, fmt.Errorf("store: encode allowed ips: %w", err)
	}
	return string(raw), nil
}

func nullableExpiry(unix int64) any {
	if unix <= 0 {
		return nil
	}
	return unix
}

func validateClientKeyInput(in ClientKeyInput, requireHash bool) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("client key name is required")
	}
	if requireHash && (in.KeyHash == "" || in.KeyPrefix == "") {
		return fmt.Errorf("client key hash and prefix are required")
	}
	if in.RPMLimit < 0 || in.RPDLimit < 0 || in.TPMLimit < 0 || in.BudgetLimit < 0 {
		return fmt.Errorf("client key limits must not be negative")
	}
	if _, err := domain.ParseResetPeriod(string(in.ResetPeriod)); err != nil {
		return err
	}
	if in.ExpiresAt < 0 {
		return fmt.Errorf("client key expiry must not be negative")
	}
	return nil
}

// CreateClientKey inserts a virtual key. The raw key never reaches this layer.
func CreateClientKey(ctx context.Context, conn *sql.DB, in ClientKeyInput) (int64, error) {
	if err := validateClientKeyInput(in, true); err != nil {
		return 0, fmt.Errorf("store: create client key: %w", err)
	}
	allowed, err := allowedModelsJSON(in.AllowedModels)
	if err != nil {
		return 0, err
	}
	allowedIPs, err := allowedIPsJSON(in.AllowedIPs)
	if err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO client_keys (
			name, key_hash, key_prefix, allowed_models_json, allowed_ips_json,
			rpm_limit, rpd_limit, tpm_limit, budget_limit, reset_period,
			cache_enabled, is_active, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, in.Name, in.KeyHash, in.KeyPrefix, allowed, allowedIPs,
		in.RPMLimit, in.RPDLimit, in.TPMLimit, in.BudgetLimit, string(in.ResetPeriod),
		boolInt(in.CacheEnabled), boolInt(in.Active), nullableExpiry(in.ExpiresAt))
	if err != nil {
		return 0, fmt.Errorf("store: insert client key: %w", err)
	}
	return result.LastInsertId()
}

// UpdateClientKey edits an existing key. Nil optional fields keep the stored
// values, so a caller that omits them cannot widen, narrow or revoke the key.
func UpdateClientKey(ctx context.Context, conn *sql.DB, id int64, in ClientKeyUpdate) (bool, error) {
	if strings.TrimSpace(in.Name) == "" {
		return false, fmt.Errorf("store: update client key: name is required")
	}
	if in.RPMLimit != nil && *in.RPMLimit < 0 ||
		in.RPDLimit != nil && *in.RPDLimit < 0 ||
		in.TPMLimit != nil && *in.TPMLimit < 0 ||
		in.BudgetLimit != nil && *in.BudgetLimit < 0 ||
		in.ExpiresAt != nil && *in.ExpiresAt < 0 {
		return false, fmt.Errorf("store: update client key: limits must not be negative")
	}

	sets := []string{"name = ?"}
	args := []any{in.Name}
	if in.AllowedModels != nil {
		allowed, err := allowedModelsJSON(*in.AllowedModels)
		if err != nil {
			return false, err
		}
		sets = append(sets, "allowed_models_json = ?")
		args = append(args, allowed)
	}
	if in.AllowedIPs != nil {
		allowedIPs, err := allowedIPsJSON(*in.AllowedIPs)
		if err != nil {
			return false, err
		}
		sets = append(sets, "allowed_ips_json = ?")
		args = append(args, allowedIPs)
	}
	if in.RPMLimit != nil {
		sets = append(sets, "rpm_limit = ?")
		args = append(args, *in.RPMLimit)
	}
	if in.RPDLimit != nil {
		sets = append(sets, "rpd_limit = ?")
		args = append(args, *in.RPDLimit)
	}
	if in.TPMLimit != nil {
		sets = append(sets, "tpm_limit = ?")
		args = append(args, *in.TPMLimit)
	}
	if in.BudgetLimit != nil {
		sets = append(sets, "budget_limit = ?")
		args = append(args, *in.BudgetLimit)
	}
	if in.ResetPeriod != nil {
		if _, err := domain.ParseResetPeriod(string(*in.ResetPeriod)); err != nil {
			return false, fmt.Errorf("store: update client key: %w", err)
		}
		sets = append(sets, "reset_period = ?")
		args = append(args, string(*in.ResetPeriod))
	}
	if in.CacheEnabled != nil {
		sets = append(sets, "cache_enabled = ?")
		args = append(args, boolInt(*in.CacheEnabled))
	}
	if in.Active != nil {
		sets = append(sets, "is_active = ?")
		args = append(args, boolInt(*in.Active))
	}
	if in.ExpiresAt != nil {
		sets = append(sets, "expires_at = ?")
		args = append(args, nullableExpiry(*in.ExpiresAt))
	}
	args = append(args, id)
	result, err := conn.ExecContext(ctx, `
		UPDATE client_keys SET `+strings.Join(sets, ", ")+` WHERE id = ?
	`, args...)
	if err != nil {
		return false, fmt.Errorf("store: update client key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update client key rows: %w", err)
	}
	return affected > 0, nil
}

// SetClientKeyActive flips only the active flag. Limits, the IP allowlist and
// the secret stay untouched.
func SetClientKeyActive(ctx context.Context, conn *sql.DB, id int64, active bool) (bool, error) {
	result, err := conn.ExecContext(ctx, `
		UPDATE client_keys SET is_active = ? WHERE id = ?
	`, boolInt(active), id)
	if err != nil {
		return false, fmt.Errorf("store: set client key active: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: set client key active rows: %w", err)
	}
	return affected > 0, nil
}

// ReissueClientKey replaces the secret of an existing key and reactivates it.
// The name, limits and budget stay in place; the old secret stops matching.
func ReissueClientKey(ctx context.Context, conn *sql.DB, id int64, keyHash, keyPrefix string) (bool, error) {
	if keyHash == "" || keyPrefix == "" {
		return false, fmt.Errorf("store: reissue client key: hash and prefix are required")
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE client_keys SET key_hash = ?, key_prefix = ?, is_active = 1 WHERE id = ?
	`, keyHash, keyPrefix, id)
	if err != nil {
		return false, fmt.Errorf("store: reissue client key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: reissue client key rows: %w", err)
	}
	return affected > 0, nil
}

// DeleteClientKey removes a virtual key. Request logs keep their denormalized
// key name, so history remains readable.
func DeleteClientKey(ctx context.Context, conn *sql.DB, id int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM client_keys WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("store: delete client key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete client key rows: %w", err)
	}
	return affected > 0, nil
}
