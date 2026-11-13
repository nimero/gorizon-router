package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
)

func TestAdminLogsHistoryRequiresSessionAndFilters(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "logs.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO request_logs (created_at, client_key_name, model_requested, model_used,
			modality, status_code, is_cache_hit, duration_ms, cost_in_base_currency)
		VALUES (?, 'app', 'chat-model', 'chat-model', 'chat', 200, 1, 12, 0)
	`, time.Now().Unix()); err != nil {
		t.Fatalf("seed log: %v", err)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		admin:     adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:        conn,
	})
	srv := f.server(t)

	anonymous, err := http.Get(srv.URL + "/admin/logs")
	if err != nil {
		t.Fatalf("anonymous: %v", err)
	}
	anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want 401", anonymous.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/logs?cache=1", nil)
	req.AddCookie(loginCookie(t, srv))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("history status = %d", resp.StatusCode)
	}

	var payload struct {
		Data []struct {
			ID             int64  `json:"ID"`
			ModelRequested string `json:"ModelRequested"`
			CacheHit       bool   `json:"CacheHit"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Data) != 1 || payload.Data[0].ID == 0 || payload.Data[0].ModelRequested != "chat-model" || !payload.Data[0].CacheHit {
		t.Errorf("history = %+v, want the cached chat-model row with an id", payload.Data)
	}

	filteredReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/logs?status=500", nil)
	filteredReq.AddCookie(loginCookie(t, srv))
	filtered, err := http.DefaultClient.Do(filteredReq)
	if err != nil {
		t.Fatalf("filtered: %v", err)
	}
	defer filtered.Body.Close()
	if err := json.NewDecoder(filtered.Body).Decode(&payload); err != nil {
		t.Fatalf("decode filtered: %v", err)
	}
	if len(payload.Data) != 0 {
		t.Errorf("status filter returned %d rows, want 0", len(payload.Data))
	}
}
