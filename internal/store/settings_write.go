package store

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gorizon-router/internal/currency"
)

var settingKeyPattern = regexp.MustCompile(`^[a-z0-9_.-]{1,64}$`)

// ValidateSettingKey keeps arbitrary JSON blobs from becoming settings rows.
func ValidateSettingKey(key string) error {
	if !settingKeyPattern.MatchString(key) {
		return fmt.Errorf("setting key must match %s", settingKeyPattern)
	}
	return nil
}

// ValidateSetting checks the settings that the router parses at runtime.
func ValidateSetting(key, value string) error {
	if err := ValidateSettingKey(key); err != nil {
		return err
	}
	switch key {
	case "currency":
		if _, err := ParseCurrency(value); err != nil {
			return err
		}
	case "custom_routes":
		if _, err := ParseCustomRoutes(value); err != nil {
			return err
		}
	case "currency_sync":
		if _, err := currency.ParseSyncConfig(value); err != nil {
			return err
		}
	case "cache_ttl_seconds":
		return validateNumber(key, value, 1, maxCacheTTLSeconds)
	case "cache_max_bytes", "cache_max_rows":
		return validateNumber(key, value, 1, math.MaxInt64)
	case FirstByteTimeoutSetting:
		return validateNumber(key, value, 1, 600)
	case HeaderTimeoutSetting, StreamIdleTimeoutSetting, BreakerWindowSetting, BreakerBaseSetting:
		return validateNumber(key, value, 1, 3600)
	case BreakerMaxSetting:
		return validateNumber(key, value, 1, 86400)
	case FailoverRetriesSetting:
		return validateNumber(key, value, 0, 5)
	case BreakerFailuresSetting:
		return validateNumber(key, value, 1, 1000)
	case ModelSyncHoursSetting:
		return validateNumber(key, value, 0, maxModelSyncHours)
	case "ui_language":
		if value != "en" && value != "ru" {
			return fmt.Errorf("ui_language must be en or ru")
		}
	}
	return nil
}

func validateNumber(key, value string, lowest, highest int64) error {
	number, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || number < lowest || number > highest {
		return fmt.Errorf("%s must be a whole number from %d to %d", key, lowest, highest)
	}
	return nil
}

// DeleteSetting removes one settings row.
func DeleteSetting(ctx context.Context, conn *sql.DB, key string) (bool, error) {
	result, err := conn.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
	if err != nil {
		return false, fmt.Errorf("store: delete setting %q: %w", key, err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("store: delete setting rows: %w", err)
	}
	return affected > 0, nil
}
