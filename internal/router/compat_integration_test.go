package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

func TestProviderCompatControlsPathAuthAndHeaders(t *testing.T) {
	var gotPath, gotAuth, gotExtra, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("x-api-key")
		gotExtra = r.Header.Get("X-Compat")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer upstream.Close()

	emptyPrefix := ""
	p := provider(1, "custom", upstream.URL)
	p.Compat = domain.CompatConfig{
		StripFields:       []string{"store"},
		AuthHeader:        "x-api-key",
		AuthPrefix:        &emptyPrefix,
		ExtraHeaders:      map[string]string{"X-Compat": "yes"},
		EndpointOverrides: map[string]string{"/v1/chat/completions": "/chat/completions"},
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{p},
		models:    []domain.Model{model(1, 1, "mock-chat", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-chat","store":true,"messages":[]}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("upstream path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "upstream-key" {
		t.Errorf("upstream auth = %q, want the raw key", gotAuth)
	}
	if gotExtra != "yes" {
		t.Errorf("compat header = %q", gotExtra)
	}
	if strings.Contains(gotBody, `"store"`) {
		t.Errorf("store was not stripped from the upstream body: %s", gotBody)
	}
}
