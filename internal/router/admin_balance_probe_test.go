package router_test

import (
	"context"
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
)

func balanceProbeFixture(t *testing.T, baseURL string) (*fixture, *httptest.Server) {
	return balanceProbeFixtureWithTimeout(t, baseURL, 0)
}

func balanceProbeFixtureWithTimeout(t *testing.T, baseURL string, timeout time.Duration) (*fixture, *httptest.Server) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "probe.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO providers (id, name, type, base_url, is_enabled)
		VALUES (1, 'probe', 'custom', ?, 1)`, baseURL); err != nil {
		t.Fatalf("seed provider: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{{
			ID: 1, Name: "probe", Type: "custom", BaseURL: baseURL,
			KeyRotation: domain.RotationRoundRobin, APIProtocol: domain.ProtocolOpenAI,
		}},
		keys:         []domain.ProviderKey{{ID: 1, ProviderID: 1, Name: "primary", APIKey: domain.Secret("sk-test"), Status: domain.KeyActive}},
		admin:        adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:           conn,
		probeTimeout: timeout,
	})
	return f, f.server(t)
}

func TestAdminBalanceProbeTestReturnsBalance(t *testing.T) {
	var authorization string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"data":{"balance":42.5}}`))
	}))
	t.Cleanup(upstream.Close)
	_, srv := balanceProbeFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)

	body := `{"key_id":1,"config":{"path":"/balance","fields":{"balance":"data.balance"},"currency":"USD"}}`
	status, response := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/balance-probe/test", body, cookie)
	if status != http.StatusOK {
		t.Fatalf("probe = %d %s", status, response)
	}
	if !strings.Contains(response, `"balance":42.5`) || !strings.Contains(response, `"currency":"USD"`) {
		t.Errorf("response = %s", response)
	}
	if authorization != "Bearer sk-test" {
		t.Errorf("authorization = %q", authorization)
	}
}

func TestAdminBalanceProbeTestReportsPathAndKeys(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"nope"}`))
	}))
	t.Cleanup(upstream.Close)
	_, srv := balanceProbeFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)

	body := `{"key_id":1,"config":{"path":"/balance","fields":{"balance":"data.balance"}}}`
	status, response := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/balance-probe/test", body, cookie)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("probe = %d %s", status, response)
	}
	if !strings.Contains(response, `"code":"http_status"`) || !strings.Contains(response, `"keys":["error"]`) {
		t.Errorf("response = %s", response)
	}
}

func TestAdminBalanceProbePresets(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	status, body := adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/balance-probe/presets", ``, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"openrouter"`) || !strings.Contains(body, `"deepseek"`) {
		t.Errorf("presets = %d %s", status, body)
	}
}

func TestAdminBalanceProbeTestHasADeadline(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	}))
	t.Cleanup(func() {
		close(release)
		upstream.Close()
	})
	_, srv := balanceProbeFixtureWithTimeout(t, upstream.URL, 50*time.Millisecond)
	cookie := loginCookie(t, srv)

	body := `{"key_id":1,"config":{"path":"/balance","fields":{"balance":"data.balance"}}}`
	start := time.Now()
	status, response := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/balance-probe/test", body, cookie)
	if status != http.StatusGatewayTimeout {
		t.Fatalf("probe = %d %s, want 504", status, response)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("probe returned after %v, want the deadline to cut it", elapsed)
	}
}
