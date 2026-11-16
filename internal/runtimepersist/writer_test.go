package runtimepersist_test

import (
	"context"
	"database/sql"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/budget"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/runtimepersist"
	"gorizon-router/internal/store"
)

func TestFlushPersistsKeyAndQuotaState(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, quota_config_json)
		VALUES (1, 1, 'primary', 'sk', '{"requests":10,"tokens":1000,"window":"5h"}')`); err != nil {
		t.Fatalf("seed key: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO client_keys (id, name, key_hash, key_prefix, budget_limit, budget_used)
		VALUES (1, 'app', 'hash', 'sk-grzn-test', 10, 1)`); err != nil {
		t.Fatalf("seed client key: %v", err)
	}

	provider := domain.Provider{ID: 1, Name: "openai", Type: "openai", BaseURL: "https://api.openai.com", KeyRotation: domain.RotationRoundRobin}
	providerKey := domain.ProviderKey{
		ID: 1, ProviderID: 1, Name: "primary", APIKey: "sk",
		Status: domain.KeyActive, Quota: domain.QuotaRule{Requests: 10, Tokens: 1000, Window: 5 * time.Hour},
	}
	keys := keypool.NewRegistry(time.Now)
	keys.Sync([]domain.Provider{provider}, []domain.ProviderKey{providerKey})
	quotas := quota.NewRegistry(time.Now)
	quotas.Sync([]domain.ProviderKey{providerKey})

	if _, err := keys.Acquire(1); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	keys.Report(1, 1, http.StatusTooManyRequests, http.Header{"Retry-After": []string{"60"}})
	quotas.Record(1, 250)
	balance := 12.5
	quotas.Observe(1, quota.Observation{Balance: &balance, Currency: "USD", At: time.Now()})

	windowStart := time.Unix(1_700_000_000, 0).UTC()
	budgets := budget.New(time.Now)
	budgets.Sync([]domain.ClientKey{{ID: 1, BudgetLimit: 10, BudgetUsed: 1, ResetPeriod: domain.ResetNever, BudgetWindowStart: windowStart}})
	budgets.Add(1, 2.5)

	writer := runtimepersist.NewWriter(conn, keys, quotas, budgets, time.Hour)
	if err := writer.Flush(ctx); err != nil {
		t.Fatalf("Flush: %v", err)
	}

	var status string
	var cooldown, lastUsed sql.NullInt64
	var quotaJSON string
	if err := conn.QueryRow(`SELECT status, cooldown_until, last_used_at, quota_state_json FROM provider_keys WHERE id = 1`).
		Scan(&status, &cooldown, &lastUsed, &quotaJSON); err != nil {
		t.Fatalf("read state: %v", err)
	}
	if status != "cooldown" || !cooldown.Valid || !lastUsed.Valid {
		t.Errorf("state = %s cooldown=%v lastUsed=%v", status, cooldown, lastUsed)
	}
	if quotaJSON == "" {
		t.Fatal("quota state was not written")
	}
	var budgetUsed float64
	var budgetStart int64
	if err := conn.QueryRow(`SELECT budget_used, budget_window_start FROM client_keys WHERE id = 1`).
		Scan(&budgetUsed, &budgetStart); err != nil {
		t.Fatalf("read budget: %v", err)
	}
	if budgetUsed != 3.5 || budgetStart != windowStart.Unix() {
		t.Errorf("budget = %v/%d, want 3.5/%d", budgetUsed, budgetStart, windowStart.Unix())
	}

	states, err := store.LoadQuotaStates(ctx, conn)
	if err != nil {
		t.Fatalf("LoadQuotaStates: %v", err)
	}
	saved, ok := states[1]
	if !ok || saved.RequestsInWindow != 1 || saved.TokensInWindow != 250 || saved.Upstream.Balance == nil || *saved.Upstream.Balance != 12.5 {
		t.Errorf("saved quota = %+v, %v", saved, ok)
	}
}
