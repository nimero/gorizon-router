package router_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
)

type fakeCurrencySync struct {
	called     bool
	err        error
	configured bool
}

func (f *fakeCurrencySync) SyncOnce(context.Context) error {
	f.called = true
	return f.err
}

func (f *fakeCurrencySync) Configured(context.Context) bool { return f.configured }

func TestAdminCurrencySyncAndStatus(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "currency.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	syncAt := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := conn.Exec(`INSERT INTO settings (key, value) VALUES ('currency_sync_at', ?)`, syncAt.Unix()); err != nil {
		t.Fatalf("seed sync time: %v", err)
	}
	money, err := currency.New("USD", map[string]float64{"EUR": 1.1})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	sync := &fakeCurrencySync{}
	f := newFixture(fixtureOpts{
		providers:    []domain.Provider{{ID: 1, Name: "p", Type: "custom", BaseURL: "https://example.com"}},
		models:       []domain.Model{{ID: 1, ProviderID: 1, ModelID: "m", Currency: "RUB"}},
		admin:        adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:           conn,
		money:        money,
		currencySync: sync,
	})
	srv := f.server(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/currency/sync", `{}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("sync = %d %s", status, body)
	}
	if !sync.called {
		t.Error("currency sync was not called")
	}
	if !strings.Contains(body, `"rates":2`) || !strings.Contains(body, `"synced_at":"2023-01-01T00:00:00Z"`) {
		t.Errorf("sync response = %s", body)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/status", ``, cookie)
	if status != http.StatusOK {
		t.Fatalf("status = %d %s", status, body)
	}
	if !strings.Contains(body, `"currency_stale":true`) || !strings.Contains(body, `"currencies_without_rate":["RUB"]`) {
		t.Errorf("status = %s", body)
	}
}

func newCurrencyAdminFixture(t *testing.T, sync *fakeCurrencySync) (*httptest.Server, *http.Cookie) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "currency.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	money, err := currency.New("USD", map[string]float64{"EUR": 1.1})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	f := newFixture(fixtureOpts{
		providers:    []domain.Provider{{ID: 1, Name: "p", Type: "custom", BaseURL: "https://example.com"}},
		models:       []domain.Model{{ID: 1, ProviderID: 1, ModelID: "m", Currency: "RUB"}},
		admin:        adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:           conn,
		money:        money,
		currencySync: sync,
	})
	srv := f.server(t)
	return srv, loginCookie(t, srv)
}

// A configured source that never synced has no rates; the dashboard must say
// so instead of reporting fresh rates.
func TestCurrencyStatusIsStaleWhenASourceNeverSynced(t *testing.T) {
	srv, cookie := newCurrencyAdminFixture(t, &fakeCurrencySync{configured: true})
	status, body := adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/status", ``, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"currency_stale":true`) {
		t.Fatalf("status = %d %s, want currency_stale true", status, body)
	}

	srv, cookie = newCurrencyAdminFixture(t, &fakeCurrencySync{})
	status, body = adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/status", ``, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"currency_stale":false`) {
		t.Fatalf("status = %d %s, want currency_stale false without a source", status, body)
	}
}

// The operator presses the button once and has to learn why it failed, not read
// a generic line.
func TestCurrencySyncFailureCarriesTheReason(t *testing.T) {
	srv, cookie := newCurrencyAdminFixture(t, &fakeCurrencySync{
		configured: true,
		err:        errors.New("currency: www.cbr.ru returned 403 Forbidden"),
	})
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/currency/sync", `{}`, cookie)
	if status != http.StatusBadGateway {
		t.Fatalf("sync = %d %s, want 502", status, body)
	}
	if !strings.Contains(body, "www.cbr.ru returned 403 Forbidden") {
		t.Errorf("response = %s, want the endpoint reason", body)
	}
}
