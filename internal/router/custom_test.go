package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
)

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
