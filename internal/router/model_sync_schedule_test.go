package router_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorizon-router/internal/router"
)

func TestScheduledSyncAddsModelsOncePerPeriod(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if _, err := io.WriteString(w, `{"data":[{"id":"fresh-model"}]}`); err != nil {
			t.Errorf("write: %v", err)
		}
	}))
	t.Cleanup(upstream.Close)

	f, _ := modelFixture(t, upstream.URL)
	scheduler, ok := f.handler.(*router.Server)
	if !ok {
		t.Fatal("the fixture handler is not the router")
	}
	ctx := context.Background()
	count := func() (n int) {
		if err := f.db.QueryRow(`SELECT COUNT(*) FROM models WHERE model_id = 'fresh-model'`).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	if _, err := f.db.Exec(`UPDATE providers SET auto_sync_models = 0`); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if err := scheduler.SyncDueModels(ctx); err != nil {
		t.Fatalf("sync: %v", err)
	}
	if calls != 0 {
		t.Fatalf("a provider without auto sync was called %d times", calls)
	}

	if _, err := f.db.Exec(`UPDATE providers SET auto_sync_models = 1; DELETE FROM settings WHERE key = 'model_sync_at'`); err != nil {
		t.Fatalf("enable: %v", err)
	}
	for range 2 {
		if err := scheduler.SyncDueModels(ctx); err != nil {
			t.Fatalf("sync: %v", err)
		}
	}
	if calls != 1 || count() != 1 {
		t.Errorf("calls = %d, models = %d, want one of each", calls, count())
	}
}
