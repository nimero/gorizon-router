package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/store"
)

// A corrupt or pointless quota rule must fail the load instead of silently
// disabling the estimator for a subscription key.
func TestLoadSnapshotRejectsInvalidQuotaRule(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://p')`)
	exec(t, conn, `
		INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, quota_config_json)
		VALUES (1, 1, 'k', 'sk-1', '{"requests":45,"window":"forever"}')
	`)

	if _, err := store.LoadSnapshot(ctx, conn); err == nil {
		t.Fatal("LoadSnapshot succeeded with an invalid quota window, want error")
	}
}
