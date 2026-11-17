package store_test

import (
	"context"
	"testing"
	"time"

	"gorizon-router/internal/store"
)

func TestDashboardStatsAveragesTTFTAsARealNumber(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	now := time.Now()

	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("exec: %v", err)
		}
	}
	exec(`INSERT INTO request_logs (created_at, model_requested, model_used, modality, status_code, ttft_ms, cost_in_base_currency)
	      VALUES (?, 'm', 'm', 'chat', 200, 100, 0.5)`, now.Unix())
	exec(`INSERT INTO request_logs (created_at, model_requested, model_used, modality, status_code, ttft_ms, cost_in_base_currency)
	      VALUES (?, 'm', 'm', 'chat', 200, 300, 1.5)`, now.Unix())
	exec(`INSERT INTO request_logs (created_at, model_requested, model_used, modality, status_code, is_cache_hit, saved_cost)
	      VALUES (?, 'm', 'm', 'chat', 200, 1, 0.25)`, now.Unix())
	exec(`INSERT INTO client_keys (id, name, key_hash, key_prefix, is_active) VALUES (1, 'k', 'h1', 'p', 1)`)
	exec(`INSERT INTO client_keys (id, name, key_hash, key_prefix, is_active) VALUES (2, 'k2', 'h2', 'p', 0)`)
	exec(`INSERT INTO proxy_pools (id, name, strategy, check_interval_sec) VALUES (1, 'p', 'round_robin', 30)`)
	exec(`INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://a')`)
	exec(`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status) VALUES (1, 1, 'k', 's', 'active')`)
	exec(`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, status) VALUES (2, 1, 'k', 's', 'disabled')`)

	stats, err := store.LoadDashboardStats(ctx, conn, now)
	if err != nil {
		t.Fatalf("LoadDashboardStats: %v", err)
	}
	if stats.Requests24h != 3 {
		t.Errorf("Requests24h = %d, want 3", stats.Requests24h)
	}
	if stats.AvgTTFTms != 200 {
		t.Errorf("AvgTTFTms = %d, want 200", stats.AvgTTFTms)
	}
	if stats.CacheHits24h != 1 {
		t.Errorf("CacheHits24h = %d, want 1", stats.CacheHits24h)
	}
	if stats.SavedCost24h != 0.25 {
		t.Errorf("SavedCost24h = %v, want 0.25", stats.SavedCost24h)
	}
	if stats.ActiveClientKeys != 1 {
		t.Errorf("ActiveClientKeys = %d, want 1", stats.ActiveClientKeys)
	}
	if stats.ActiveProviderKeys != 1 {
		t.Errorf("ActiveProviderKeys = %d, want 1", stats.ActiveProviderKeys)
	}
}
