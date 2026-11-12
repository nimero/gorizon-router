package responsecache_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/responsecache"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return conn
}

var now = time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)

func TestHashIsStableAcrossFieldOrderAndWhitespace(t *testing.T) {
	a := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"temperature":0}`)
	b := []byte("{\n  \"temperature\": 0,\n  \"messages\": [{\"content\": \"hi\", \"role\": \"user\"}],\n  \"model\": \"m\"\n}")

	hashA, err := responsecache.Hash("/v1/chat/completions", a)
	if err != nil {
		t.Fatalf("Hash(a): %v", err)
	}
	hashB, err := responsecache.Hash("/v1/chat/completions", b)
	if err != nil {
		t.Fatalf("Hash(b): %v", err)
	}
	if hashA != hashB {
		t.Errorf("hashes differ for the same normalized request")
	}
}

func TestHashSeparatesEndpointsModelsAndPayloads(t *testing.T) {
	body := []byte(`{"model":"m","messages":[]}`)

	first, _ := responsecache.Hash("/v1/chat/completions", body)
	otherPath, _ := responsecache.Hash("/v1/embeddings", body)
	if first == otherPath {
		t.Error("path is not part of the key")
	}

	changed := []byte(`{"model":"m2","messages":[]}`)
	otherModel, _ := responsecache.Hash("/v1/chat/completions", changed)
	if first == otherModel {
		t.Error("model is not part of the key")
	}
}

func TestStoreAndLookupRoundTrip(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()

	body := []byte(`{"id":"chatcmpl-1"}`)
	if err := cache.Store(ctx, responsecache.Entry{
		Hash: "hash-1", Model: "m", Modality: "chat", Body: body, PromptTokens: 5, CompletionTokens: 7,
	}); err != nil {
		t.Fatalf("Store: %v", err)
	}

	entry, ok, err := cache.Lookup(ctx, "hash-1")
	if err != nil || !ok {
		t.Fatalf("Lookup = %v, %v", ok, err)
	}
	if string(entry.Body) != string(body) || entry.PromptTokens != 5 || entry.CompletionTokens != 7 {
		t.Errorf("entry = %+v", entry)
	}

	var hits int64
	if err := conn.QueryRow(`SELECT hit_count FROM response_cache WHERE hash = 'hash-1'`).Scan(&hits); err != nil {
		t.Fatalf("hit_count: %v", err)
	}
	if hits != 1 {
		t.Errorf("hit_count = %d, want 1", hits)
	}
}

func TestExpiredEntryIsAMiss(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		Hash: "hash-exp", Model: "m", Modality: "chat", Body: []byte("x"),
		ExpiresAt: now.Add(-time.Second),
	}); err != nil {
		t.Fatalf("Store: %v", err)
	}
	if _, ok, err := cache.Lookup(ctx, "hash-exp"); err != nil || ok {
		t.Errorf("expired lookup ok=%v err=%v, want a miss", ok, err)
	}
}

func TestStoreRefreshesAnExistingEntry(t *testing.T) {
	conn := testDB(t)
	current := now
	cache := responsecache.New(conn, time.Hour, func() time.Time { return current })
	ctx := context.Background()

	cache.Store(ctx, responsecache.Entry{Hash: "h", Model: "m", Modality: "chat", Body: []byte("old")})
	cache.Lookup(ctx, "h")
	current = current.Add(30 * time.Minute)
	cache.Store(ctx, responsecache.Entry{Hash: "h", Model: "m", Modality: "chat", Body: []byte("new")})

	entry, ok, _ := cache.Lookup(ctx, "h")
	if !ok || string(entry.Body) != "new" {
		t.Errorf("entry = %+v, want the refreshed body", entry)
	}
	var hits int64
	conn.QueryRow(`SELECT hit_count FROM response_cache WHERE hash = 'h'`).Scan(&hits)
	if hits != 2 {
		t.Errorf("hit_count = %d, want 2 preserved across refresh", hits)
	}
}
