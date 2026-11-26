package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
)

func adminResourceFixture(t *testing.T) (*fixture, *httptest.Server) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "admin.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []string{
		`INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'main', 'round_robin')`,
		`INSERT INTO proxies (id, pool_id, url, protocol, is_alive) VALUES (1, 1, 'http://user:pass@10.0.0.1:8080', 'http', 1)`,
		`INSERT INTO providers (id, name, type, base_url, proxy_pool_id, kill_switch) VALUES (1, 'openai', 'openai', 'https://api.openai.com', 1, 1)`,
		`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status) VALUES (10, 1, 'primary', 'sk-very-secret-key-1234', 1, 'active')`,
		`INSERT INTO client_keys (id, name, key_hash, key_prefix, budget_limit, budget_used) VALUES (1, 'app', 'hash-1', 'sk-grzn-ab', 25, 7.5)`,
		`INSERT INTO combos (id, name, strategy, targets_json) VALUES (1, 'smart', 'fallback', '[{"Model":"chat-model","Weight":1}]')`,
		`INSERT INTO settings (key, value) VALUES ('currency', '{"base":"USD","rates":{}}')`,
		`INSERT INTO settings (key, value) VALUES ('admin_password_hash', '$2a$hash')`,
	}
	for _, query := range seed {
		if _, err := conn.Exec(query); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	primary := key(10, 1, "sk-very-secret-key-1234")
	primary.Quota = domain.QuotaRule{Requests: 10, Tokens: 1000, Window: time.Hour}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		keys:      []domain.ProviderKey{primary},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "chat-model", Weight: 1}},
		}},
		proxies: proxy.NewState([]proxy.Config{{
			ID: 1, PoolID: 1, URL: "http://user:pass@10.0.0.1:8080",
			Protocol: proxy.ProtocolHTTP, Strategy: "round_robin",
		}}),
		admin: adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:    conn,
	})
	return f, f.server(t)
}

func adminGet(t *testing.T, srv *httptest.Server, path string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(loginCookie(t, srv))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, readBody(t, resp)
}

func TestAdminMutationRejectsBodyWithoutJSONContentType(t *testing.T) {
	_, srv := adminResourceFixture(t)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/admin/settings",
		strings.NewReader(`{"key":"test","value":"value"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(loginWithPassword(t, srv, "hunter2"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post setting: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("body without Content-Type = %d, want 415", resp.StatusCode)
	}
}

func TestAdminResourceEndpointsRequireSession(t *testing.T) {
	_, srv := adminResourceFixture(t)
	for _, path := range []string{"/admin/providers", "/admin/quotas", "/admin/client-keys", "/admin/combos", "/admin/proxies", "/admin/settings"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("anonymous %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("anonymous %s = %d, want 401", path, resp.StatusCode)
		}
	}
}

func TestAdminProvidersUseLiveKeyStatusAndHideSecrets(t *testing.T) {
	f, srv := adminResourceFixture(t)
	f.keys.Report(1, 10, http.StatusTooManyRequests, http.Header{"Retry-After": []string{"60"}})

	status, body := adminGet(t, srv, "/admin/providers")
	if status != http.StatusOK {
		t.Fatalf("providers status = %d", status)
	}
	if strings.Contains(body, "sk-very-secret-key-1234") {
		t.Errorf("providers response leaked the raw key")
	}
	if !strings.Contains(body, "...1234") {
		t.Errorf("providers response lost the key hint: %s", body)
	}
	if !strings.Contains(body, `"Status":"cooldown"`) {
		t.Errorf("providers response did not use the keypool status: %s", body)
	}
	if !strings.Contains(body, `"KillSwitch":true`) || !strings.Contains(body, `"ModelCount":0`) {
		t.Errorf("providers response missing config: %s", body)
	}
	if strings.Contains(body, "0001-01-01") {
		t.Errorf("providers response emitted a zero timestamp instead of null: %s", body)
	}
}

func TestAdminQuotasReportRuntimeWindowsAndUpstreamBalance(t *testing.T) {
	f, srv := adminResourceFixture(t)
	f.quotas.Record(10, 250)
	balance := 14.2
	remaining := int64(7)
	f.quotas.Observe(10, quota.Observation{
		Balance:           &balance,
		Currency:          "USD",
		RemainingRequests: &remaining,
		At:                time.Now(),
	})

	status, body := adminGet(t, srv, "/admin/quotas")
	if status != http.StatusOK {
		t.Fatalf("quotas status = %d", status)
	}
	var payload struct {
		Data []struct {
			KeyName          string   `json:"key_name"`
			RuleRequests     int64    `json:"rule_requests"`
			RuleTokens       int64    `json:"rule_tokens"`
			RequestsInWindow int64    `json:"requests_in_window"`
			TokensInWindow   int64    `json:"tokens_in_window"`
			Balance          *float64 `json:"balance"`
			Currency         string   `json:"currency"`
			Remaining        *int64   `json:"remaining_requests"`
			WindowResetsAt   string   `json:"window_resets_at"`
			ObservedAt       string   `json:"observed_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Data) != 1 {
		t.Fatalf("rows = %d, want 1", len(payload.Data))
	}
	row := payload.Data[0]
	if row.KeyName != "primary" || row.RuleRequests != 10 || row.RuleTokens != 1000 {
		t.Errorf("rule = %+v", row)
	}
	if row.RequestsInWindow != 1 || row.TokensInWindow != 250 {
		t.Errorf("window = %d requests / %d tokens", row.RequestsInWindow, row.TokensInWindow)
	}
	if row.Balance == nil || *row.Balance != 14.2 || row.Currency != "USD" || row.Remaining == nil || *row.Remaining != 7 {
		t.Errorf("upstream = %+v", row)
	}
	if row.WindowResetsAt == "" || row.ObservedAt == "" {
		t.Errorf("timestamps missing: %+v", row)
	}
}

func TestAdminKeyResetRestoresThePool(t *testing.T) {
	f, srv := adminResourceFixture(t)
	f.keys.Report(1, 10, http.StatusUnauthorized, nil)
	if _, err := f.keys.Acquire(1); err == nil {
		t.Fatal("killed key was still acquirable")
	}

	anonymous, err := http.Post(srv.URL+"/admin/providers/1/keys/10/reset", "application/json", nil)
	if err != nil {
		t.Fatalf("anonymous reset: %v", err)
	}
	anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous reset = %d, want 401", anonymous.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/admin/providers/1/keys/10/reset", nil)
	req.AddCookie(loginCookie(t, srv))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("reset: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reset status = %d", resp.StatusCode)
	}
	if _, err := f.keys.Acquire(1); err != nil {
		t.Errorf("key is still unavailable after reset: %v", err)
	}

	foreign, _ := http.NewRequest(http.MethodPost, srv.URL+"/admin/providers/2/keys/10/reset", nil)
	foreign.AddCookie(loginCookie(t, srv))
	foreignResp, err := http.DefaultClient.Do(foreign)
	if err != nil {
		t.Fatalf("foreign reset: %v", err)
	}
	defer foreignResp.Body.Close()
	if foreignResp.StatusCode != http.StatusNotFound {
		t.Errorf("foreign reset = %d, want 404", foreignResp.StatusCode)
	}
}

func TestAdminResourceReadsReturnRealRowsSafely(t *testing.T) {
	_, srv := adminResourceFixture(t)

	status, body := adminGet(t, srv, "/admin/client-keys")
	if status != http.StatusOK || !strings.Contains(body, "sk-grzn-ab") || !strings.Contains(body, `"BudgetLimit":25`) {
		t.Errorf("client keys = %d %s", status, body)
	}

	status, body = adminGet(t, srv, "/admin/combos")
	if status != http.StatusOK || !strings.Contains(body, "smart") || !strings.Contains(body, "chat-model") {
		t.Errorf("combos = %d %s", status, body)
	}

	status, body = adminGet(t, srv, "/admin/proxies")
	if status != http.StatusOK || !strings.Contains(body, "10.0.0.1:8080") {
		t.Errorf("proxies = %d %s", status, body)
	}
	if strings.Contains(body, "user:pass") {
		t.Errorf("proxies response leaked proxy credentials: %s", body)
	}
	if !strings.Contains(body, `"Alive":false`) || !strings.Contains(body, `"LatencyMs":0`) {
		t.Errorf("proxies response did not use the live health state: %s", body)
	}

	status, body = adminGet(t, srv, "/admin/settings")
	if status != http.StatusOK || !strings.Contains(body, "USD") {
		t.Errorf("settings = %d %s", status, body)
	}
	if strings.Contains(body, "$2a$hash") || strings.Contains(body, "admin_password_hash") {
		t.Errorf("settings response listed a key managed by a dedicated endpoint: %s", body)
	}
}
