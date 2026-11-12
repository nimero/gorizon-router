package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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
