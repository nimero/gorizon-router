package quota_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/netguard"
	"gorizon-router/internal/quota"
)

func balanceProvider(id int64, base string, probe domain.BalanceProbe) domain.Provider {
	return domain.Provider{ID: id, Name: "provider", Type: "custom", BaseURL: base, BalanceProbe: probe}
}

func balanceKey(id, providerID int64, secret string) domain.ProviderKey {
	return domain.ProviderKey{ID: id, ProviderID: providerID, Name: "key", APIKey: domain.Secret(secret), Status: domain.KeyActive}
}

func probeServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProbeBalanceShapes(t *testing.T) {
	tests := []struct {
		name     string
		probe    domain.BalanceProbe
		body     string
		balance  float64
		currency string
	}{
		{
			name:  "flat balance",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "balance"}, Currency: "USD"},
			body:  `{"balance":12.5}`, balance: 12.5, currency: "USD",
		},
		{
			name:  "nested path",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "data.account.balance"}, Currency: "USD"},
			body:  `{"data":{"account":{"balance":7}}}`, balance: 7, currency: "USD",
		},
		{
			name:  "total minus used",
			probe: domain.BalanceProbe{Path: "/credits", Fields: domain.BalanceProbeFields{Total: "total", Used: "used"}, Currency: "USD"},
			body:  `{"total":20,"used":1.5}`, balance: 18.5, currency: "USD",
		},
		{
			name:  "numeric string",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "value"}, Currency: "EUR"},
			body:  `{"value":"110.00"}`, balance: 110, currency: "EUR",
		},
		{
			name: "deepseek response",
			probe: domain.BalanceProbe{
				Path: "/user/balance",
				Fields: domain.BalanceProbeFields{
					Balance: "balance_infos[0].total_balance", Currency: "balance_infos[0].currency",
				},
				Currency: "CNY",
			},
			body: `{"balance_infos":[{"currency":"RUB","total_balance":"42.50"}]}`, balance: 42.5, currency: "RUB",
		},
		{
			name:  "divisor",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "cents"}, Currency: "USD", Divisor: 100},
			body:  `{"cents":12345}`, balance: 123.45, currency: "USD",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := probeServer(t, tt.body)
			obs, err := quota.ProbeBalance(context.Background(), srv.Client(), balanceProvider(1, srv.URL, tt.probe), balanceKey(1, 1, "sk"))
			if err != nil {
				t.Fatalf("ProbeBalance: %v", err)
			}
			if obs.Balance == nil || *obs.Balance != tt.balance {
				t.Errorf("balance = %v, want %v", obs.Balance, tt.balance)
			}
			if obs.Currency != tt.currency {
				t.Errorf("currency = %q, want %q", obs.Currency, tt.currency)
			}
		})
	}
}

func TestProbeBalanceNullTotalReportsNoBalance(t *testing.T) {
	srv := probeServer(t, `{"data":{"usage":0.5,"limit":null}}`)
	probe := domain.BalanceProbe{
		Path: "/api/v1/auth/key", Method: "GET",
		Fields: domain.BalanceProbeFields{Total: "data.limit", Used: "data.usage"}, Currency: "USD",
	}
	obs, err := quota.ProbeBalance(context.Background(), srv.Client(), balanceProvider(1, srv.URL, probe), balanceKey(1, 1, "sk"))
	if err != nil {
		t.Fatalf("ProbeBalance: %v", err)
	}
	if obs.Balance != nil {
		t.Errorf("balance = %v, want none", obs.Balance)
	}
}

func TestProbeBalanceErrors(t *testing.T) {
	tests := []struct {
		name   string
		probe  domain.BalanceProbe
		status int
		body   string
		code   string
		detail string
	}{
		{
			name:  "missing path",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "data.balance"}},
			body:  `{"data":{}}`, code: "path_not_found", detail: "data.balance",
		},
		{
			name:  "not a number",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "value"}},
			body:  `{"value":"plenty"}`, code: "not_a_number", detail: "value",
		},
		{
			name:  "NaN",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "value"}},
			body:  `{"value":"NaN"}`, code: "not_a_number", detail: "value",
		},
		{
			name:  "Infinity",
			probe: domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "value"}},
			body:  `{"value":"+Inf"}`, code: "not_a_number", detail: "value",
		},
		{
			name:   "http status",
			probe:  domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "value"}},
			status: http.StatusUnauthorized, body: `{"error":"nope"}`, code: "http_status", detail: "401",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tt.status != 0 {
					w.WriteHeader(tt.status)
				}
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)
			_, err := quota.ProbeBalance(context.Background(), srv.Client(), balanceProvider(1, srv.URL, tt.probe), balanceKey(1, 1, "sk"))
			var probeErr *quota.ProbeError
			if !errors.As(err, &probeErr) {
				t.Fatalf("error = %v, want ProbeError", err)
			}
			if probeErr.Code != tt.code || probeErr.Detail != tt.detail {
				t.Errorf("error = %s: %s, want %s: %s", probeErr.Code, probeErr.Detail, tt.code, tt.detail)
			}
		})
	}
}

func TestProbeBalanceDoesNotFollowCrossOriginRedirect(t *testing.T) {
	var canaryHits atomic.Int64
	canary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		canaryHits.Add(1)
		_, _ = w.Write([]byte(`{"balance":1}`))
	}))
	t.Cleanup(canary.Close)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, canary.URL, http.StatusFound)
	}))
	t.Cleanup(origin.Close)

	probe := domain.BalanceProbe{Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "balance"}}
	client := netguard.Client(0)
	if _, err := quota.ProbeBalance(context.Background(), client, balanceProvider(1, origin.URL, probe), balanceKey(1, 1, "sk")); err == nil {
		t.Fatal("cross-origin redirect was followed")
	}
	if canaryHits.Load() != 0 {
		t.Errorf("canary received %d requests", canaryHits.Load())
	}
}

func TestProbeBalanceUsesConfiguredAuthAndHeaders(t *testing.T) {
	var authorization, custom string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		custom = r.Header.Get("X-Balance")
		_, _ = w.Write([]byte(`{"balance":1}`))
	}))
	t.Cleanup(srv.Close)
	prefix := "Token "
	probe := domain.BalanceProbe{
		Path: "/balance", Fields: domain.BalanceProbeFields{Balance: "balance"},
		AuthHeader: "Authorization", AuthPrefix: &prefix,
		ExtraHeaders: map[string]string{"X-Balance": "yes"},
	}
	if _, err := quota.ProbeBalance(context.Background(), srv.Client(), balanceProvider(1, srv.URL, probe), balanceKey(1, 1, "secret")); err != nil {
		t.Fatalf("ProbeBalance: %v", err)
	}
	if authorization != "Token secret" || custom != "yes" {
		t.Errorf("headers = %q %q", authorization, custom)
	}
}
