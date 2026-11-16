package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

// A corrupt quota row is ignored instead of failing the whole hot load: one
// bad row must not brick startup or every admin read.
func TestLoadSnapshotIgnoresInvalidQuotaRule(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://p')`)
	exec(t, conn, `
		INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, quota_config_json)
		VALUES (1, 1, 'k', 'sk-1', '{"requests":45,"window":"forever"}')
	`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	if len(cfg.ProviderKeys) != 1 {
		t.Fatalf("provider keys = %d, want 1", len(cfg.ProviderKeys))
	}
	if cfg.ProviderKeys[0].Quota != (domain.QuotaRule{}) {
		t.Errorf("quota = %+v, want the invalid rule ignored", cfg.ProviderKeys[0].Quota)
	}
}
