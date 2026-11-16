package quota_test

import (
	"context"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
)

type routeCapture struct {
	route proxy.Route
	seen  bool
}

func (r *routeCapture) RoundTrip(req *http.Request) (*http.Response, error) {
	r.route, r.seen = proxy.RouteFrom(req.Context())
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":{"usage":0,"limit":10}}`)),
		Request:    req,
	}, nil
}

func pollProvider(id int64, typ, baseURL string) domain.Provider {
	return domain.Provider{ID: id, Name: typ, Type: typ, BaseURL: baseURL}
}

func pollKey(id, providerID int64, secret string) domain.ProviderKey {
	return domain.ProviderKey{
		ID:         id,
		ProviderID: providerID,
		Name:       "key",
		APIKey:     domain.Secret(secret),
		Status:     domain.KeyActive,
	}
}

func TestOpenRouterProbeReadsRemainingCredit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/key" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-or" {
			t.Errorf("Authorization = %q, want the bearer key", got)
		}
		w.Write([]byte(`{"data":{"label":"x","usage":0.5,"limit":10,"is_free_tier":false}}`))
	}))
	defer srv.Close()

	obs, err := quota.OpenRouterProbe{Client: srv.Client()}.Probe(
		context.Background(), pollProvider(1, "openrouter", srv.URL), pollKey(1, 1, "sk-or"))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if obs.Balance == nil || math.Abs(*obs.Balance-9.5) > 1e-9 {
		t.Errorf("balance = %v, want 9.5", obs.Balance)
	}
	if obs.Currency != "USD" {
		t.Errorf("currency = %q, want USD", obs.Currency)
	}
}

func TestProbeUsesTheProviderProxyRoute(t *testing.T) {
	capture := &routeCapture{}
	provider := pollProvider(1, "openrouter", "http://provider.invalid")
	poolID := int64(42)
	provider.ProxyPoolID = &poolID
	key := pollKey(1, 1, "sk-or")
	stickyID := int64(7)
	key.StickyProxyID = &stickyID

	if _, err := (quota.OpenRouterProbe{Client: &http.Client{Transport: capture}}).Probe(context.Background(), provider, key); err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if !capture.seen || capture.route.PoolID != poolID || capture.route.StickyProxyID != stickyID {
		t.Errorf("route = %+v, seen=%v, want pool %d sticky %d", capture.route, capture.seen, poolID, stickyID)
	}
}

func TestOpenRouterProbeReportsNoBalanceForUnlimitedKeys(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"usage":0.5,"limit":null}}`))
	}))
	defer srv.Close()

	obs, err := quota.OpenRouterProbe{Client: srv.Client()}.Probe(
		context.Background(), pollProvider(1, "openrouter", srv.URL), pollKey(1, 1, "sk-or"))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if obs.Balance != nil {
		t.Errorf("balance = %v, want none", obs.Balance)
	}
}

func TestDeepSeekProbeReadsBalance(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/balance" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"110.50"}]}`))
	}))
	defer srv.Close()

	obs, err := quota.DeepSeekProbe{Client: srv.Client()}.Probe(
		context.Background(), pollProvider(1, "deepseek", srv.URL), pollKey(1, 1, "sk-ds"))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if obs.Balance == nil || math.Abs(*obs.Balance-110.5) > 1e-9 {
		t.Errorf("balance = %v, want 110.5", obs.Balance)
	}
	if obs.Currency != "CNY" {
		t.Errorf("currency = %q, want CNY", obs.Currency)
	}
}

func TestProbesRejectBrokenResponses(t *testing.T) {
	tests := []struct {
		name string
		code int
		body string
		run  func(*http.Client, string) (quota.Observation, error)
	}{
		{
			name: "openrouter non-200",
			code: http.StatusInternalServerError,
			body: `{}`,
			run: func(c *http.Client, base string) (quota.Observation, error) {
				return quota.OpenRouterProbe{Client: c}.Probe(context.Background(), pollProvider(1, "openrouter", base), pollKey(1, 1, "sk"))
			},
		},
		{
			name: "openrouter malformed json",
			code: http.StatusOK,
			body: `{`,
			run: func(c *http.Client, base string) (quota.Observation, error) {
				return quota.OpenRouterProbe{Client: c}.Probe(context.Background(), pollProvider(1, "openrouter", base), pollKey(1, 1, "sk"))
			},
		},
		{
			name: "deepseek without balance info",
			code: http.StatusOK,
			body: `{"is_available":true,"balance_infos":[]}`,
			run: func(c *http.Client, base string) (quota.Observation, error) {
				return quota.DeepSeekProbe{Client: c}.Probe(context.Background(), pollProvider(1, "deepseek", base), pollKey(1, 1, "sk"))
			},
		},
		{
			name: "deepseek with a non-numeric balance",
			code: http.StatusOK,
			body: `{"balance_infos":[{"currency":"CNY","total_balance":"plenty"}]}`,
			run: func(c *http.Client, base string) (quota.Observation, error) {
				return quota.DeepSeekProbe{Client: c}.Probe(context.Background(), pollProvider(1, "deepseek", base), pollKey(1, 1, "sk"))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.code)
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			if _, err := tt.run(srv.Client(), srv.URL); err == nil {
				t.Fatal("Probe succeeded on a broken response, want error")
			}
		})
	}
}

func TestOpenRouterProbeAcceptsAnAPISuffixedBase(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/auth/key" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"data":{"usage":1,"limit":5}}`))
	}))
	defer srv.Close()

	obs, err := quota.OpenRouterProbe{Client: srv.Client()}.Probe(
		context.Background(), pollProvider(1, "openrouter", srv.URL+"/api"), pollKey(1, 1, "sk-or"))
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if obs.Balance == nil || math.Abs(*obs.Balance-4) > 1e-9 {
		t.Errorf("balance = %v, want 4", obs.Balance)
	}
}
