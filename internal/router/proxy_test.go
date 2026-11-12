package router_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
)

func TestChatStreamsChunksWithoutBuffering(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer upstream-key" {
			t.Errorf("upstream Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		io.WriteString(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		<-release
		io.WriteString(w, "data: second\n\n")
		w.(http.Flusher).Flush()
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","stream":true}`), "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content type = %q, want text/event-stream", ct)
	}

	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read first chunk: %v", err)
	}
	if !strings.Contains(line, "first") {
		t.Fatalf("first chunk = %q, want the first event before upstream finishes", line)
	}
	close(release)
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read rest: %v", err)
	}
	if !strings.Contains(string(rest), "second") {
		t.Errorf("rest = %q, want the second event", rest)
	}
}

func TestClientDisconnectCancelsUpstream(t *testing.T) {
	started := make(chan struct{})
	canceled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","stream":true}`))
	req.Header.Set("Authorization", "Bearer "+testClientKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream never started")
	}
	cancel()

	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream context was not cancelled after the client left")
	}
}

func TestRateLimitedKeyRotatesToTheNextKey(t *testing.T) {
	var seen []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		seen = append(seen, auth)
		if auth == "Bearer key-1" {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 1, "key-2")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model"}`), "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 after rotating", resp.StatusCode)
	}
	if len(seen) != 2 || seen[1] != "Bearer key-2" {
		t.Errorf("upstream auth sequence = %v, want key-1 then key-2", seen)
	}
	st, ok := f.keys.Key(1, 1)
	if !ok || st.Status != domain.KeyCooldown {
		t.Errorf("key 1 = %+v, want cooldown", st)
	}
}

func TestRejectedKeyIsKilledAndTheNextServes(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer dead-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "dead-key"), key(2, 1, "live-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model"}`), "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200 after killing the rejected key", resp.StatusCode)
	}
	st, _ := f.keys.Key(1, 1)
	if st.Status != domain.KeyExhausted {
		t.Errorf("rejected key status = %s, want exhausted", st.Status)
	}
}

func TestComboFallsBackToTheNextTargetOn5xx(t *testing.T) {
	var badCalls, goodCalls atomic.Int64
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		badCalls.Add(1)
		http.Error(w, "boom", http.StatusBadGateway)
	}))
	defer bad.Close()
	good := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		goodCalls.Add(1)
		w.Write([]byte(`{"from":"good"}`))
	}))
	defer good.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", bad.URL), provider(2, "openai", good.URL)},
		models:    []domain.Model{model(1, 1, "bad-model", 1), model(2, 2, "good-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "bad-model", Weight: 1}, {Model: "good-model", Weight: 1}},
		}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart"}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "good") {
		t.Fatalf("status = %d body = %q, want the good target", resp.StatusCode, body)
	}
	if badCalls.Load() != 1 || goodCalls.Load() != 1 {
		t.Errorf("calls bad=%d good=%d, want one each", badCalls.Load(), goodCalls.Load())
	}
}

func TestComboCheapestFirstSkipsTheExpensiveTarget(t *testing.T) {
	var cheapCalls, expensiveCalls atomic.Int64
	cheap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cheapCalls.Add(1)
		w.Write([]byte(`{"from":"cheap"}`))
	}))
	defer cheap.Close()
	expensive := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		expensiveCalls.Add(1)
		w.Write([]byte(`{"from":"expensive"}`))
	}))
	defer expensive.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", expensive.URL), provider(2, "openai", cheap.URL)},
		models:    []domain.Model{model(1, 1, "expensive-model", 50), model(2, 2, "cheap-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "cheap", Strategy: domain.ComboCheapestFirst,
			Targets: []domain.ComboTarget{{Model: "expensive-model", Weight: 1}, {Model: "cheap-model", Weight: 1}},
		}},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"cheap"}`), "application/json")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if cheapCalls.Load() != 1 || expensiveCalls.Load() != 0 {
		t.Errorf("calls cheap=%d expensive=%d, want only the cheap target", cheapCalls.Load(), expensiveCalls.Load())
	}
}

func TestFirstByteTimeoutFallsBackToTheNextTarget(t *testing.T) {
	slowCanceled := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(slowCanceled)
	}))
	defer slow.Close()
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		io.WriteString(w, "data: fast\n\n")
	}))
	defer fast.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", slow.URL), provider(2, "openai", fast.URL)},
		models:    []domain.Model{model(1, 1, "slow-model", 1), model(2, 2, "fast-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1"), key(2, 2, "key-2")},
		combos: []domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{{Model: "slow-model", Weight: 1}, {Model: "fast-model", Weight: 1}},
		}},
		firstByte: 100 * time.Millisecond,
	})
	srv := f.server(t)

	start := time.Now()
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"smart","stream":true}`), "application/json")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK || !strings.Contains(body, "fast") {
		t.Fatalf("status = %d body = %q, want the fast target", resp.StatusCode, body)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("fallback took %v, want it under 2s", elapsed)
	}
	select {
	case <-slowCanceled:
	case <-time.After(2 * time.Second):
		t.Error("slow upstream was not cancelled after the first-byte timeout")
	}
}

func TestKillSwitchBlocksBeforeAnyDial(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
	}))
	defer upstream.Close()

	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	proxyURL := "http://" + closed.Addr().String()
	closed.Close()

	poolID := int64(1)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{{ID: 1, Name: "p1", Type: "openai", BaseURL: upstream.URL, KeyRotation: domain.RotationRoundRobin, ProxyPoolID: &poolID}},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "key-1")},
		proxies: proxy.NewState([]proxy.Config{
			{ID: 1, PoolID: 1, URL: proxyURL, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
		}),
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model"}`), "application/json")
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503 from the kill switch", resp.StatusCode)
	}
	if calls.Load() != 0 {
		t.Errorf("upstream was called %d times, kill switch leaked", calls.Load())
	}
}
