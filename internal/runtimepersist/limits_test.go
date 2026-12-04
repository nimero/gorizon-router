package runtimepersist_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/ratelimit"
	"gorizon-router/internal/runtimepersist"
	"gorizon-router/internal/store"
)

func TestClientLimitsSurviveARestart(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(filepath.Join(t.TempDir(), "limits.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (1, 'app', 'hash', 'sk')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	key := domain.ClientKey{ID: 1, RPDLimit: 1}

	before := ratelimit.NewRegistry(time.Now)
	before.Sync([]domain.ClientKey{key})
	if !before.Allow(key) {
		t.Fatal("the first request was refused")
	}
	writer := runtimepersist.NewWriter(conn, nil, nil, nil, 0).PersistLimits(before)
	if err := writer.Flush(ctx); err != nil {
		t.Fatalf("flush: %v", err)
	}

	states, err := store.LoadLimitStates(ctx, conn)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	after := ratelimit.NewRegistry(time.Now)
	after.Sync([]domain.ClientKey{key})
	after.Restore(states)
	if after.Allow(key) {
		t.Error("the daily limit was reset by the restart")
	}
}
