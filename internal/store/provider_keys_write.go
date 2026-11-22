package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"gorizon-router/internal/domain"
)

// maxQuotaWindowSeconds is the largest positive window that fits in a
// time.Duration; beyond it, seconds*time.Second wraps negative.
const maxQuotaWindowSeconds = int64(math.MaxInt64) / int64(time.Second)

func validateQuotaWindow(seconds int64) error {
	if seconds <= 0 || seconds > maxQuotaWindowSeconds {
		return fmt.Errorf("quota window must be between 1 and %d seconds", maxQuotaWindowSeconds)
	}
	return nil
}

// ProviderKeyInput is a key row from the provider card.
type ProviderKeyInput struct {
	Name               string
	APIKey             string // empty on update keeps the stored secret
	Weight             int
	StickyProxyID      *int64
	QuotaRequests      int64
	QuotaTokens        int64
	QuotaWindowSeconds int64
}

func (in ProviderKeyInput) quotaJSON() (any, error) {
	if in.QuotaRequests == 0 && in.QuotaTokens == 0 {
		return nil, nil
	}
	if in.QuotaRequests < 0 || in.QuotaTokens < 0 {
		return nil, fmt.Errorf("quota limits must not be negative")
	}
	if err := validateQuotaWindow(in.QuotaWindowSeconds); err != nil {
		return nil, err
	}
	window := (time.Duration(in.QuotaWindowSeconds) * time.Second).String()
	raw, err := json.Marshal(map[string]any{
		"requests": in.QuotaRequests,
		"tokens":   in.QuotaTokens,
		"window":   window,
	})
	if err != nil {
		return nil, fmt.Errorf("store: encode provider key quota: %w", err)
	}
	return string(raw), nil
}

func validateProviderKeyInput(in ProviderKeyInput, requireSecret bool) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("key name is required")
	}
	if in.Weight < 0 {
		return fmt.Errorf("key weight must not be negative")
	}
	if requireSecret && strings.TrimSpace(in.APIKey) == "" {
		return fmt.Errorf("api key is required")
	}
	if in.QuotaRequests < 0 || in.QuotaTokens < 0 {
		return fmt.Errorf("quota limits must not be negative")
	}
	if in.QuotaRequests > 0 || in.QuotaTokens > 0 {
		if err := validateQuotaWindow(in.QuotaWindowSeconds); err != nil {
			return err
		}
	}
	return nil
}

// CreateProviderKey inserts one key and returns its id.
func CreateProviderKey(ctx context.Context, conn *sql.DB, providerID int64, in ProviderKeyInput) (int64, error) {
	if in.Weight == 0 {
		in.Weight = 1
	}
	if err := validateProviderKeyInput(in, true); err != nil {
		return 0, fmt.Errorf("store: create provider key: %w", err)
	}
	quota, err := in.quotaJSON()
	if err != nil {
		return 0, err
	}
	secret, err := sealSecret(in.APIKey)
	if err != nil {
		return 0, fmt.Errorf("store: encrypt provider key: %w", err)
	}
	result, err := conn.ExecContext(ctx, `
		INSERT INTO provider_keys (provider_id, name, api_key_or_token, weight, sticky_proxy_id, quota_config_json)
		VALUES (?, ?, ?, ?, ?, ?)
	`, providerID, in.Name, secret, in.Weight, nullableID(in.StickyProxyID), quota)
	if err != nil {
		return 0, fmt.Errorf("store: insert provider key: %w", err)
	}
	return result.LastInsertId()
}

// UpdateProviderKey updates the editable fields. An empty APIKey keeps the
// existing secret, so the admin never has to re-enter it.
func UpdateProviderKey(ctx context.Context, conn *sql.DB, providerID, keyID int64, in ProviderKeyInput) (bool, error) {
	if in.Weight == 0 {
		in.Weight = 1
	}
	if err := validateProviderKeyInput(in, false); err != nil {
		return false, fmt.Errorf("store: update provider key: %w", err)
	}
	quota, err := in.quotaJSON()
	if err != nil {
		return false, err
	}
	sets := []string{"name = ?", "weight = ?", "sticky_proxy_id = ?", "quota_config_json = ?"}
	args := []any{in.Name, in.Weight, nullableID(in.StickyProxyID), quota}
	if in.APIKey != "" {
		secret, err := sealSecret(in.APIKey)
		if err != nil {
			return false, fmt.Errorf("store: encrypt provider key: %w", err)
		}
		sets = append(sets, "api_key_or_token = ?", "status = ?", "cooldown_until = NULL")
		args = append(args, secret, string(domain.KeyActive))
	}
	args = append(args, keyID, providerID)
	result, err := conn.ExecContext(ctx,
		"UPDATE provider_keys SET "+strings.Join(sets, ", ")+" WHERE id = ? AND provider_id = ?", args...)
	if err != nil {
		return false, fmt.Errorf("store: update provider key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: update provider key rows: %w", err)
	}
	return affected > 0, nil
}

// SetProviderKeyActive pauses or resumes one key.
func SetProviderKeyActive(ctx context.Context, conn *sql.DB, providerID, keyID int64, active bool) (bool, error) {
	status := domain.KeyDisabled
	if active {
		status = domain.KeyActive
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE provider_keys SET status = ?, cooldown_until = NULL
		WHERE id = ? AND provider_id = ?
	`, string(status), keyID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: set provider key active: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: set provider key active rows: %w", err)
	}
	return affected > 0, nil
}

// SetProviderKeyQuota replaces the rolling-window rule. Zero limits clear it.
func SetProviderKeyQuota(ctx context.Context, conn *sql.DB, providerID, keyID int64, requests, tokens, windowSeconds int64) (bool, error) {
	if requests < 0 || tokens < 0 {
		return false, fmt.Errorf("store: invalid quota limits")
	}
	if requests > 0 || tokens > 0 {
		if err := validateQuotaWindow(windowSeconds); err != nil {
			return false, err
		}
	}
	in := ProviderKeyInput{QuotaRequests: requests, QuotaTokens: tokens, QuotaWindowSeconds: windowSeconds}
	quota, err := in.quotaJSON()
	if err != nil {
		return false, err
	}
	result, err := conn.ExecContext(ctx, `
		UPDATE provider_keys SET quota_config_json = ?
		WHERE id = ? AND provider_id = ?
	`, quota, keyID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: set provider key quota: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: set provider key quota rows: %w", err)
	}
	return affected > 0, nil
}

func DeleteProviderKey(ctx context.Context, conn *sql.DB, providerID, keyID int64) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM provider_keys WHERE id = ? AND provider_id = ?`, keyID, providerID)
	if err != nil {
		return false, fmt.Errorf("store: delete provider key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete provider key rows: %w", err)
	}
	return affected > 0, nil
}
