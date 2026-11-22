package router_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/clientip"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func allowedACL(t *testing.T, values ...string) domain.IPACL {
	t.Helper()
	acl, err := domain.ParseIPACL(values)
	if err != nil {
		t.Fatalf("ParseIPACL: %v", err)
	}
	return acl
}

func TestClientKeyIPACLBlocksForeignAddress(t *testing.T) {
	var calls atomic.Int64
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("clientip.New: %v", err)
	}
	client := domain.ClientKey{
		ID: 1, Name: "app", KeyHash: hashKey(testClientKey),
		AllowedIPs: allowedACL(t, "203.0.113.10"),
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "mock-chat", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream")},
		client:    client,
		clientIP:  resolver,
	})
	srv := f.server(t)

	req, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-chat","messages":[]}`))
	req.Header.Set("X-Forwarded-For", "198.51.100.7")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	readBody(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("foreign ip = %d, want 403", resp.StatusCode)
	}
	if calls.Load() != 0 {
		t.Errorf("blocked request reached the upstream %d times", calls.Load())
	}

	req, _ = newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-chat","messages":[]}`))
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("allowed request: %v", err)
	}
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("allowed ip = %d, want 200", resp.StatusCode)
	}
}

func TestUpstreamRequestAndClientResponseDropLeakyHeaders(t *testing.T) {
	var mu sync.Mutex
	var seen http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = r.Header.Clone()
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "https://upstream.example")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Alt-Svc", `h3=":443"`)
		w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		w.Header().Set("Connection", "X-Upstream-Hop")
		w.Header().Set("X-Upstream-Hop", "drop")
		w.Header().Set("X-Upstream", "keep")
		w.Write([]byte(`{"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "mock-chat", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream")},
	})
	srv := f.server(t)

	req, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-chat","messages":[]}`))
	leaky := map[string]string{
		"X-Forwarded-For":  "1.2.3.4",
		"Forwarded":        "for=1.2.3.4",
		"X-Real-IP":        "1.2.3.4",
		"CF-Connecting-IP": "1.2.3.4",
		"True-Client-IP":   "1.2.3.4",
		"Via":              "1.1 evil.example",
		"Origin":           "https://evil.example",
		"Referer":          "https://evil.example/steal",
		"Sec-Fetch-Site":   "cross-site",
		"Sec-Ch-Ua":        "chromium",
	}
	for name, value := range leaky {
		req.Header.Set(name, value)
	}
	req.Header.Set("Connection", "X-Hop")
	req.Header.Set("X-Hop", "drop")
	req.Header.Set("X-Keep-Me", "yes")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	mu.Lock()
	upstreamHeaders := seen
	mu.Unlock()
	for name := range leaky {
		if value := upstreamHeaders.Get(name); value != "" {
			t.Errorf("upstream received %s: %q", name, value)
		}
	}
	if upstreamHeaders.Get("X-Hop") != "" {
		t.Error("a Connection-listed header reached the upstream")
	}
	if upstreamHeaders.Get("X-Keep-Me") != "yes" {
		t.Error("an ordinary client header was dropped")
	}

	if values := resp.Header.Values("Access-Control-Allow-Origin"); len(values) != 1 {
		t.Errorf("Access-Control-Allow-Origin = %v, want exactly one value", values)
	}
	if resp.Header.Get("Alt-Svc") != "" || resp.Header.Get("Strict-Transport-Security") != "" {
		t.Error("transport policy headers leaked from the upstream")
	}
	if resp.Header.Get("X-Upstream-Hop") != "" {
		t.Error("a Connection-listed upstream header reached the client")
	}
	if resp.Header.Get("X-Upstream") != "keep" {
		t.Error("an ordinary upstream header was dropped")
	}
}

func TestCORSPreflightDefaultsToWildcard(t *testing.T) {
	f := newFixture(fixtureOpts{})
	srv := f.server(t)

	req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/v1/chat/completions", nil)
	req.Header.Set("Origin", "https://web.example")
	req.Header.Set("Access-Control-Request-Method", "POST")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("preflight: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Errorf("preflight = %d, want 204", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("allow-origin = %q, want *", got)
	}
}

func TestCORSAllowListRejectsUnknownOrigin(t *testing.T) {
	f := newFixture(fixtureOpts{corsOrigins: []string{"https://app.example"}})
	srv := f.server(t)

	preflight := func(origin string) int {
		req, _ := http.NewRequest(http.MethodOptions, srv.URL+"/v1/chat/completions", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", "POST")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("preflight: %v", err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := preflight("https://evil.example"); code != http.StatusForbidden {
		t.Errorf("unknown origin = %d, want 403", code)
	}
	if code := preflight("https://app.example"); code != http.StatusNoContent {
		t.Errorf("allowed origin = %d, want 204", code)
	}
}

func TestTrustedOriginAllowsAdminMutation(t *testing.T) {
	_, conn := startLogs(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	f := newFixture(fixtureOpts{
		admin:          adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		trustedOrigins: []string{"https://ops.example"},
		db:             conn,
	})
	srv := f.server(t)
	cookie := loginCookie(t, srv)

	post := func(origin string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/admin/settings",
			strings.NewReader(`{"key":"audit_origin","value":"1"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.AddCookie(cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("admin request: %v", err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := post("https://ops.example"); code != http.StatusCreated {
		t.Errorf("trusted origin = %d, want 201", code)
	}
	if code := post("https://evil.example"); code != http.StatusForbidden {
		t.Errorf("untrusted origin = %d, want 403", code)
	}
}

func TestProviderBaseVersionIsNotDuplicated(t *testing.T) {
	var seen string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "custom", upstream.URL+"/v1")},
		models:    []domain.Model{model(1, 1, "mock-chat", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream")},
	})
	srv := f.server(t)
	resp := f.request(t, "POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"mock-chat","messages":[]}`), "application/json")
	readBody(t, resp)
	if seen != "/v1/chat/completions" {
		t.Errorf("upstream path = %q, want /v1/chat/completions", seen)
	}
}

func TestRejectedRequestsAreLogged(t *testing.T) {
	writer, conn := startLogs(t)
	client := domain.ClientKey{
		ID: 1, Name: "app", KeyHash: hashKey(testClientKey),
		AllowedModels: []string{"allowed-model", "missing-model"},
	}
	f := newFixture(fixtureOpts{client: client, logs: writer, db: conn})
	srv := f.server(t)

	denied, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"denied-model","messages":[]}`))
	deniedResp, err := http.DefaultClient.Do(denied)
	if err != nil {
		t.Fatalf("denied request: %v", err)
	}
	readBody(t, deniedResp)
	if deniedResp.StatusCode != http.StatusForbidden {
		t.Fatalf("denied = %d, want 403", deniedResp.StatusCode)
	}

	missing, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"missing-model","messages":[]}`))
	missingResp, err := http.DefaultClient.Do(missing)
	if err != nil {
		t.Fatalf("missing request: %v", err)
	}
	readBody(t, missingResp)
	if missingResp.StatusCode != http.StatusNotFound {
		t.Fatalf("missing = %d, want 404", missingResp.StatusCode)
	}

	waitForLog(t, conn)
	events, err := store.QueryLogs(context.Background(), conn, store.LogFilter{Limit: 10})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(events) < 2 {
		t.Fatalf("events = %d, want the rejected requests logged", len(events))
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.ModelRequested+"|"+strconv.Itoa(event.StatusCode)] = true
	}
	if !seen["denied-model|403"] {
		t.Errorf("ACL rejection is missing from the log: %+v", events)
	}
	if !seen["missing-model|404"] {
		t.Errorf("model-not-found rejection is missing from the log: %+v", events)
	}
}

func TestUpstreamPolicyIsInjectedAndReported(t *testing.T) {
	var received []byte
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"provider":"NovitaAI","usage":{"prompt_tokens":1,"completion_tokens":2}}`))
	}))
	defer upstream.Close()

	writer, conn := startLogs(t)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openrouter", upstream.URL)},
		models: []domain.Model{{
			ID: 1, ProviderID: 1, ModelID: "deepseek/v4", Modality: domain.ModalityChat,
			Upstream: domain.UpstreamConfig{
				Order:     []string{"NovitaAI", "Venice"},
				ExtraBody: map[string]any{"seed": float64(7)},
			},
		}},
		keys:  []domain.ProviderKey{key(1, 1, "upstream")},
		logs:  writer,
		db:    conn,
		money: nil,
	})
	srv := f.server(t)

	req, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"deepseek/v4","messages":[{"role":"user","content":"hi"}]}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	readBody(t, resp)

	var payload map[string]any
	if err := json.Unmarshal(received, &payload); err != nil {
		t.Fatalf("upstream body %q: %v", received, err)
	}
	providerObject, ok := payload["provider"].(map[string]any)
	if !ok {
		t.Fatalf("upstream body has no provider object: %s", received)
	}
	order, _ := providerObject["order"].([]any)
	if len(order) != 2 || order[0] != "NovitaAI" {
		t.Errorf("provider.order = %v", providerObject["order"])
	}
	if payload["seed"] != float64(7) {
		t.Errorf("extra body seed = %v", payload["seed"])
	}

	waitForLog(t, conn)
	events, err := store.QueryLogs(context.Background(), conn, store.LogFilter{Limit: 10})
	if err != nil {
		t.Fatalf("QueryLogs: %v", err)
	}
	if len(events) == 0 || events[0].SubProvider != "NovitaAI" {
		t.Errorf("events = %+v, want sub_provider NovitaAI", events)
	}
}
