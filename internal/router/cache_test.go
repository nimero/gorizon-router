package router_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/responsecache"
)

func testResponses(t *testing.T, clientKeyIDs ...int64) *responsecache.Cache {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("open cache db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate cache db: %v", err)
	}
	if len(clientKeyIDs) == 0 {
		clientKeyIDs = []int64{1}
	}
	for _, id := range clientKeyIDs {
		if _, err := conn.Exec(`
			INSERT INTO client_keys (id, name, key_hash, key_prefix)
			VALUES (?, ?, ?, ?)
		`, id, "test", fmt.Sprintf("hash-%d", id), "sk-grzn-test"); err != nil {
			t.Fatalf("insert client key %d: %v", id, err)
		}
	}
	return responsecache.New(conn, time.Hour, time.Now)
}

func cachedFixture(t *testing.T, upstream *atomic.Int64) *fixture {
	t.Helper()
	server := newCountingUpstream(t, upstream)
	return newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", server)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		responses: testResponses(t),
	})
}

func waitStored(t *testing.T, f *fixture) {
	t.Helper()
	if f.responses != nil {
		f.responses.Wait()
	}
}

func TestChatCachesAtTemperatureZero(t *testing.T) {
	var calls atomic.Int64
	f := cachedFixture(t, &calls)
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":0,"messages":[{"role":"user","content":"hi"}]}`
	first := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	firstBody := readBody(t, first)
	if first.StatusCode != 200 {
		t.Fatalf("first status = %d", first.StatusCode)
	}
	waitStored(t, f)

	second := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	secondBody := readBody(t, second)

	if second.Header.Get("X-Gorizon-Cache") != "hit" {
		t.Errorf("second response did not report a cache hit")
	}
	if secondBody != firstBody {
		t.Errorf("cached body = %q, want %q", secondBody, firstBody)
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestCacheStoresDecodedBodyWhenClientAsksForBrotli(t *testing.T) {
	plain := `{"id":"x","usage":{"prompt_tokens":1,"completion_tokens":1}}`
	var seenEncoding atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenEncoding.Store(r.Header.Get("Accept-Encoding"))
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write([]byte(plain))
		_ = zw.Close()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip")
		_, _ = w.Write(buf.Bytes())
	}))
	t.Cleanup(upstream.Close)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		responses: testResponses(t),
	})
	srv := f.server(t)

	call := func() (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest("POST", srv.URL+"/v1/chat/completions",
			strings.NewReader(`{"model":"chat-model","temperature":0,"messages":[]}`))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+testClientKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept-Encoding", "br")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		return resp, readBody(t, resp)
	}

	first, firstBody := call()
	waitStored(t, f)
	second, secondBody := call()
	if first.StatusCode != 200 || second.StatusCode != 200 {
		t.Fatalf("statuses = %d, %d", first.StatusCode, second.StatusCode)
	}
	if seenEncoding.Load() == "br" {
		t.Errorf("upstream saw the client Accept-Encoding: br")
	}
	if firstBody != plain || secondBody != plain {
		t.Errorf("bodies = %q, %q, want plain %q", firstBody, secondBody, plain)
	}
	if second.Header.Get("X-Gorizon-Cache") != "hit" {
		t.Errorf("second response did not report a cache hit")
	}
}

func TestChatAtTemperatureOneIsNotCached(t *testing.T) {
	var calls atomic.Int64
	f := cachedFixture(t, &calls)
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":1,"messages":[]}`
	for i := 0; i < 2; i++ {
		resp := f.request(t, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
		readBody(t, resp)
	}
	if calls.Load() != 2 {
		t.Errorf("upstream calls = %d, want 2 without caching", calls.Load())
	}
}

func TestCacheHeaderForcesCaching(t *testing.T) {
	var calls atomic.Int64
	f := cachedFixture(t, &calls)
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":1,"messages":[]}`
	req, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("X-Gorizon-Cache", "true")
	first, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("first request: %v", err)
	}
	readBody(t, first)
	waitStored(t, f)

	req, _ = newAuthedRequest("POST", srv.URL+"/v1/chat/completions", strings.NewReader(body))
	req.Header.Set("X-Gorizon-Cache", "true")
	second, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("second request: %v", err)
	}
	if second.Header.Get("X-Gorizon-Cache") != "hit" {
		t.Errorf("forced cache response did not report a hit")
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1", calls.Load())
	}
}

func TestResponseCacheIsScopedToClientKey(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"resp-%d","usage":{"prompt_tokens":1,"completion_tokens":1}}`, n)
	}))
	t.Cleanup(upstream.Close)

	const (
		keyA = "sk-grzn-client-a"
		keyB = "sk-grzn-client-b"
	)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		clients: []domain.ClientKey{
			{ID: 1, Name: "a", KeyHash: hashKey(keyA)},
			{ID: 2, Name: "b", KeyHash: hashKey(keyB)},
		},
		responses: testResponses(t, 1, 2),
	})
	srv := f.server(t)

	body := `{"model":"chat-model","temperature":0,"messages":[{"role":"user","content":"hi"}]}`
	send := func(rawKey string) (*http.Response, string) {
		t.Helper()
		resp := f.requestWithKey(t, rawKey, "POST", srv.URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
		return resp, readBody(t, resp)
	}

	first, firstBody := send(keyA)
	if first.Header.Get("X-Gorizon-Cache") == "hit" {
		t.Fatalf("first request for key A was already a hit")
	}
	waitStored(t, f)
	second, secondBody := send(keyA)
	if second.Header.Get("X-Gorizon-Cache") != "hit" || secondBody != firstBody {
		t.Fatalf("key A did not replay its own entry: hit=%q body=%q", second.Header.Get("X-Gorizon-Cache"), secondBody)
	}

	other, otherBody := send(keyB)
	if other.Header.Get("X-Gorizon-Cache") == "hit" {
		t.Fatalf("key B read key A's cache entry")
	}
	waitStored(t, f)
	if otherBody == firstBody {
		t.Fatalf("key B received key A's cached body")
	}
	if calls.Load() != 2 {
		t.Errorf("upstream calls = %d, want 2 (one per client key)", calls.Load())
	}

	again, againBody := send(keyA)
	if again.Header.Get("X-Gorizon-Cache") != "hit" || againBody != firstBody {
		t.Errorf("key B's request overwrote key A's entry: hit=%q body=%q", again.Header.Get("X-Gorizon-Cache"), againBody)
	}
}

func TestRerankCacheSeparatesDifferentQueries(t *testing.T) {
	var calls atomic.Int64
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "rerank-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		responses: testResponses(t),
	})
	srv := f.server(t)

	first := `{"model":"rerank-model","query":"first","documents":["doc a"]}`
	second := `{"model":"rerank-model","query":"second","documents":["doc b"]}`
	for _, body := range []string{first, second} {
		resp := f.request(t, "POST", srv.URL+"/v1/rerank", strings.NewReader(body), "application/json")
		readBody(t, resp)
		if resp.Header.Get("X-Gorizon-Cache") == "hit" {
			t.Fatalf("different rerank bodies shared a cache entry")
		}
	}
	if calls.Load() != 2 {
		t.Errorf("upstream calls = %d, want 2", calls.Load())
	}
}

func TestEmbeddingsCacheWithoutOptIn(t *testing.T) {
	var calls atomic.Int64
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "embed-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		responses: testResponses(t),
	})
	srv := f.server(t)

	body := `{"model":"embed-model","input":"hello"}`
	for i := 0; i < 2; i++ {
		resp := f.request(t, "POST", srv.URL+"/v1/embeddings", strings.NewReader(body), "application/json")
		readBody(t, resp)
		waitStored(t, f)
	}
	if calls.Load() != 1 {
		t.Errorf("upstream calls = %d, want 1 for default embedding caching", calls.Load())
	}
}

// A cached non-stream body replayed to a client that asked for a stream is one
// data frame holding a whole completion, which no stream reader can parse.
func TestStreamRequestsAreNotServedFromTheCache(t *testing.T) {
	var calls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"stream":true`) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, `data: {"id":"c1","object":"chat.completion.chunk","choices":[{"delta":{"content":"hi"}}]}`+"\n\n")
			io.WriteString(w, "data: [DONE]\n\n")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"resp-1","object":"chat.completion","usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	t.Cleanup(upstream.Close)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		responses: testResponses(t, 1),
	})
	srv := f.server(t)

	plain := `{"model":"chat-model","temperature":0,"messages":[{"role":"user","content":"hi"}]}`
	readBody(t, f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(plain), "application/json"))
	waitStored(t, f)

	streaming := `{"model":"chat-model","temperature":0,"stream":true,"messages":[{"role":"user","content":"hi"}]}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(streaming), "application/json")
	body := readBody(t, resp)
	if resp.Header.Get("X-Gorizon-Cache") == "hit" {
		t.Fatalf("the stream request was answered from the cache: %q", body)
	}
	if !strings.Contains(body, `"object":"chat.completion.chunk"`) {
		t.Fatalf("stream body = %q, want real stream frames", body)
	}
	if calls.Load() != 2 {
		t.Errorf("upstream calls = %d, want 2 (the stream request must reach the provider)", calls.Load())
	}
}
