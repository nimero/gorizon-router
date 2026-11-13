package router_test

import (
	"net/http"
	"strings"
	"testing"

	"gorizon-router/internal/domain"
)

func TestHealthzChecksTheDatabase(t *testing.T) {
	_, srv := adminResourceFixture(t)
	resp, err := http.Get(srv.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	body := readBody(t, resp)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"status":"ok"`) {
		t.Errorf("healthz = %d %s", resp.StatusCode, body)
	}

	noDB := newFixture(fixtureOpts{providers: []domain.Provider{provider(1, "openai", "https://unused")}})
	plain := noDB.server(t)
	down, err := http.Get(plain.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz without db: %v", err)
	}
	down.Body.Close()
	if down.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("healthz without db = %d, want 503", down.StatusCode)
	}
}
