package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
)

type delayedSuccessTransport struct {
	delay time.Duration
}

func (t delayedSuccessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	time.Sleep(t.delay)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"ok":true}`)),
		Request:    req,
	}, nil
}

func TestCustomHeaderTimeoutWinsOverALateSuccess(t *testing.T) {
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/late", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers:     []domain.Provider{provider(1, "openai", "https://unused")},
		keys:          []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:        routes,
		headerTimeout: 20 * time.Millisecond,
		upstream:      &http.Client{Transport: delayedSuccessTransport{delay: 80 * time.Millisecond}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/custom/late/v1/models", nil, "")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d body = %s, want 504", resp.StatusCode, body)
	}
}

func TestCustomRoutePassesPayloadThrough(t *testing.T) {
	var gotMethod, gotPath, gotQuery, gotAuth, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		gotAuth, gotBody = r.Header.Get("Authorization"), string(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/my-service", ProviderID: 1}})

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:    routes,
	})
	srv := f.server(t)

	req, _ := newAuthedRequest("PUT", srv.URL+"/custom/my-service/v1/run?x=1", strings.NewReader(`{"payload":"as-is"}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want 201", resp.StatusCode)
	}
	if gotMethod != "PUT" || gotPath != "/v1/run" || gotQuery != "x=1" {
		t.Errorf("upstream = %s %s?%s", gotMethod, gotPath, gotQuery)
	}
	if gotAuth != "Bearer custom-key" {
		t.Errorf("auth = %q", gotAuth)
	}
	if gotBody != `{"payload":"as-is"}` {
		t.Errorf("body = %q, want the payload untouched", gotBody)
	}
}

func TestCustomRouteDoesNotRelayCookies(t *testing.T) {
	var seenCookie string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie = r.Header.Get("Cookie")
		w.Header().Set("Set-Cookie", "planted=1; Path=/")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/mock", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:    routes,
	})
	srv := f.server(t)

	req, _ := newAuthedRequest("GET", srv.URL+"/custom/mock/echo", nil)
	req.Header.Set("Cookie", "client=secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	readBody(t, resp)
	if seenCookie != "" {
		t.Errorf("upstream saw Cookie %q", seenCookie)
	}
	if got := resp.Header.Get("Set-Cookie"); got != "" {
		t.Errorf("client saw upstream Set-Cookie %q", got)
	}
}

func TestCustomRouteRejectsOversizedBody(t *testing.T) {
	var calls atomic.Int64
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/mock", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers:  []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		keys:       []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:     routes,
		customBody: 10,
	})
	srv := f.server(t)

	resp := f.request(t, "POST", srv.URL+"/custom/mock/echo", strings.NewReader(strings.Repeat("x", 20)), "application/octet-stream")
	readBody(t, resp)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized custom body = %d, want 413", resp.StatusCode)
	}
}

func TestCustomRouteRejectsDotSegments(t *testing.T) {
	var calls atomic.Int64
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/mock", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:    routes,
	})
	srv := f.server(t)

	resp := f.request(t, "GET", srv.URL+"/custom/mock/../secret", nil, "")
	readBody(t, resp)
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("dot-segment path = %d, want 400", resp.StatusCode)
	}
	if calls.Load() != 0 {
		t.Errorf("dot-segment path reached the upstream %d times", calls.Load())
	}
}

func TestCustomRouteHonorsAllowedModels(t *testing.T) {
	var calls atomic.Int64
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/my-service", ProviderID: 1}})

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		client: domain.ClientKey{
			ID: 1, Name: "restricted", KeyHash: hashKey(testClientKey),
			AllowedModels: []string{"cheap-chat"},
		},
		routes: routes,
	})
	srv := f.server(t)

	denied := f.request(t, "POST", srv.URL+"/custom/my-service/v1/chat/completions",
		strings.NewReader(`{"model":"expensive-chat"}`), "application/json")
	readBody(t, denied)
	if denied.StatusCode != http.StatusForbidden {
		t.Fatalf("restricted custom route = %d, want 403", denied.StatusCode)
	}
	if calls.Load() != 0 {
		t.Fatalf("restricted custom route reached the upstream %d times", calls.Load())
	}

	grantedRoutes := customroute.NewRegistry()
	grantedRoutes.Sync([]customroute.Route{{Prefix: "/custom/my-service", ProviderID: 1}})
	granted := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		client: domain.ClientKey{
			ID: 1, Name: "granted", KeyHash: hashKey(testClientKey),
			AllowedModels: []string{"custom:/custom/my-service"},
		},
		routes: grantedRoutes,
	})
	grantedServer := granted.server(t)
	allowed := granted.request(t, "POST", grantedServer.URL+"/custom/my-service/v1/run",
		strings.NewReader(`{"payload":"x"}`), "application/json")
	readBody(t, allowed)
	if allowed.StatusCode != http.StatusOK {
		t.Errorf("granted custom route = %d, want 200", allowed.StatusCode)
	}
	if calls.Load() != 1 {
		t.Errorf("granted custom route upstream calls = %d, want 1", calls.Load())
	}
}

func TestUnknownCustomRouteIs404(t *testing.T) {
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/known", ProviderID: 1}})

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		routes:    routes,
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/custom/other/x", strings.NewReader("x"), "application/json")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

// A 429 from a custom route must reach the client with a Retry-After and must
// count against the provider breaker, or a throttled provider looks healthy.
func TestCustomRouteForwardsA429WithRetryAfter(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"slow down"}`))
	}))
	defer upstream.Close()

	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/limited", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{key(1, 1, "custom-key")},
		routes:    routes,
		breaker:   breaker.New(breaker.Config{Failures: 1, Window: time.Minute, Base: time.Second, Max: time.Minute}, time.Now),
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/custom/limited/v1/models", nil, "")
	readBody(t, resp)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want the upstream 429", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Error("429 without Retry-After: the client cannot back off")
	}
	if snapshot := f.breaker.Snapshot(1); snapshot.State != breaker.StateOpen {
		t.Errorf("breaker = %s after a 429, want it counted as a failure", snapshot.State)
	}
}
