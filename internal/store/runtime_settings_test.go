package store_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/responsecache"
	"gorizon-router/internal/store"
)

func TestCacheAndSyncSettings(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "settings.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ttl, limits, err := store.LoadCacheSettings(ctx, conn)
	if err != nil || ttl != 24*time.Hour || limits.MaxBytes != responsecache.DefaultMaxBytes {
		t.Fatalf("defaults = %v %+v %v", ttl, limits, err)
	}
	period, last, err := store.LoadModelSyncSchedule(ctx, conn)
	if err != nil || period != 24*time.Hour || !last.IsZero() {
		t.Fatalf("sync defaults = %v %v %v", period, last, err)
	}
	for key, value := range map[string]string{"cache_ttl_seconds": "120", "cache_max_bytes": "2048", "cache_max_rows": "oops", "model_sync_hours": "0"} {
		if err := store.SetSetting(ctx, conn, key, value); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}
	ttl, limits, err = store.LoadCacheSettings(ctx, conn)
	if err != nil || ttl != 2*time.Minute || limits.MaxBytes != 2048 || limits.MaxRows != responsecache.DefaultMaxRows {
		t.Errorf("stored = %v %+v %v", ttl, limits, err)
	}
	if period, _, err = store.LoadModelSyncSchedule(ctx, conn); err != nil || period != 0 {
		t.Errorf("disabled sync period = %v %v", period, err)
	}
	for key, value := range map[string]string{"cache_ttl_seconds": "0", "cache_max_rows": "-1", "model_sync_hours": "daily"} {
		if err := store.ValidateSetting(key, value); err == nil {
			t.Errorf("%s accepted %q", key, value)
		}
	}
}
