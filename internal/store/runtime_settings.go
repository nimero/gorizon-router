package store

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	"gorizon-router/internal/responsecache"
)

const (
	// ModelSyncHoursSetting is the model sync period in hours; 0 turns it off.
	ModelSyncHoursSetting = "model_sync_hours"
	// ModelSyncAtSetting records the last scheduled sync, so restarts do not repeat it.
	ModelSyncAtSetting = "model_sync_at"

	defaultCacheTTL       = 24 * time.Hour
	defaultModelSyncHours = 24
	maxCacheTTLSeconds    = 10 * 365 * 24 * 3600
	maxModelSyncHours     = 24 * 365
)

func settingNumber(ctx context.Context, conn *sql.DB, key string) (int64, bool, error) {
	raw, err := GetSetting(ctx, conn, key)
	if err != nil {
		return 0, false, err
	}
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	return value, err == nil, nil
}

// LoadCacheSettings returns the response cache lifetime and budget, with the
// defaults for anything unset or unusable.
func LoadCacheSettings(ctx context.Context, conn *sql.DB) (time.Duration, responsecache.Limits, error) {
	ttl := defaultCacheTTL
	limits := responsecache.Limits{MaxBytes: responsecache.DefaultMaxBytes, MaxRows: responsecache.DefaultMaxRows}
	seconds, ok, err := settingNumber(ctx, conn, "cache_ttl_seconds")
	if err != nil {
		return ttl, limits, err
	}
	if ok && seconds > 0 && seconds <= maxCacheTTLSeconds {
		ttl = time.Duration(seconds) * time.Second
	}
	size, ok, err := settingNumber(ctx, conn, "cache_max_bytes")
	if err != nil {
		return ttl, limits, err
	}
	if ok && size > 0 {
		limits.MaxBytes = size
	}
	rows, ok, err := settingNumber(ctx, conn, "cache_max_rows")
	if err != nil {
		return ttl, limits, err
	}
	if ok && rows > 0 {
		limits.MaxRows = int(rows)
	}
	return ttl, limits, nil
}

// LoadModelSyncSchedule returns the sync period (zero when off) and the time of
// the last scheduled run.
func LoadModelSyncSchedule(ctx context.Context, conn *sql.DB) (time.Duration, time.Time, error) {
	hours, ok, err := settingNumber(ctx, conn, ModelSyncHoursSetting)
	if err != nil {
		return 0, time.Time{}, err
	}
	if !ok || hours < 0 || hours > maxModelSyncHours {
		hours = defaultModelSyncHours
	}
	at, ok, err := settingNumber(ctx, conn, ModelSyncAtSetting)
	if err != nil {
		return 0, time.Time{}, err
	}
	var last time.Time
	if ok {
		last = time.Unix(at, 0)
	}
	return time.Duration(hours) * time.Hour, last, nil
}

// AutoSyncProviderIDs lists the enabled providers that asked for model sync.
func AutoSyncProviderIDs(ctx context.Context, conn *sql.DB) ([]int64, error) {
	rows, err := conn.QueryContext(ctx, `SELECT id FROM providers WHERE auto_sync_models = 1 AND is_enabled = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
