package store_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"gorizon-router/internal/store"
)

func TestLoadQuotaStates(t *testing.T) {
	conn := logDB(t)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', 'https://api.openai.com')`)
	reset := time.Date(2026, 11, 13, 18, 0, 0, 0, time.UTC).Unix()
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, quota_state_json)
		VALUES (10, 1, 'primary', 'sk', ?)`, `{"requests":2,"tokens":300,"window_resets_at":`+
		strconv.FormatInt(reset, 10)+`,"remaining_requests":7,"balance":12.5,"currency":"USD","observed_at":`+strconv.FormatInt(reset, 10)+`}`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token)
		VALUES (11, 1, 'empty', 'sk')`)

	states, err := store.LoadQuotaStates(context.Background(), conn)
	if err != nil {
		t.Fatalf("LoadQuotaStates: %v", err)
	}
	snap, ok := states[10]
	if !ok {
		t.Fatalf("key 10 missing from %+v", states)
	}
	if snap.RequestsInWindow != 2 || snap.TokensInWindow != 300 {
		t.Errorf("window = %d/%d", snap.RequestsInWindow, snap.TokensInWindow)
	}
	if !snap.WindowResetsAt.Equal(time.Unix(reset, 0).UTC()) {
		t.Errorf("window reset = %v", snap.WindowResetsAt)
	}
	if snap.Upstream.Balance == nil || *snap.Upstream.Balance != 12.5 || snap.Upstream.Currency != "USD" {
		t.Errorf("upstream = %+v", snap.Upstream)
	}
	if _, ok := states[11]; ok {
		t.Errorf("empty state should be skipped")
	}
}
