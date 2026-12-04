package ratelimit_test

import (
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/ratelimit"
)

func TestRestoredWindowsKeepCountingAndExpire(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	clock := func() time.Time { return now }
	key := domain.ClientKey{ID: 1, RPDLimit: 2}

	before := ratelimit.NewRegistry(clock)
	before.Sync([]domain.ClientKey{key})
	if !before.Allow(key) || !before.Allow(key) {
		t.Fatal("the first two requests were refused")
	}
	saved := before.Snapshots()

	now = now.Add(time.Hour)
	after := ratelimit.NewRegistry(clock)
	after.Sync([]domain.ClientKey{key})
	after.Restore(saved)
	if after.Allow(key) {
		t.Fatal("a restart reset the daily limit")
	}
	now = now.Add(24 * time.Hour)
	if !after.Allow(key) {
		t.Error("restored requests never left the window")
	}
}
