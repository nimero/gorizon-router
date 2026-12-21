package responsecache_test

import (
	"context"
	"database/sql"
	"fmt"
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
	for _, id := range []int64{1, 2} {
		if _, err := conn.Exec(`
			INSERT INTO client_keys (id, name, key_hash, key_prefix)
			VALUES (?, ?, ?, ?)
		`, id, "test", fmt.Sprintf("hash-%d", id), "sk-grzn-test"); err != nil {
			t.Fatalf("insert client key %d: %v", id, err)
		}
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

func TestHashSeparatesResponseAffectingFields(t *testing.T) {
	cases := []struct {
		name string
		path string
		a    string
		b    string
	}{
		{
			name: "rerank query",
			path: "/v1/rerank",
			a:    `{"model":"m","query":"first","documents":["doc"]}`,
			b:    `{"model":"m","query":"second","documents":["doc"]}`,
		},
		{
			name: "rerank documents",
			path: "/v1/rerank",
			a:    `{"model":"m","query":"q","documents":["doc a"]}`,
			b:    `{"model":"m","query":"q","documents":["doc b"]}`,
		},
		{
			name: "completions prompt",
			path: "/v1/completions",
			a:    `{"model":"m","prompt":"first","max_tokens":16}`,
			b:    `{"model":"m","prompt":"second","max_tokens":16}`,
		},
		{
			name: "messages system",
			path: "/v1/messages",
			a:    `{"model":"m","system":"first","messages":[]}`,
			b:    `{"model":"m","system":"second","messages":[]}`,
		},
		{
			name: "messages max_tokens",
			path: "/v1/messages",
			a:    `{"model":"m","max_tokens":16,"messages":[]}`,
			b:    `{"model":"m","max_tokens":32,"messages":[]}`,
		},
		{
			name: "embeddings dimensions",
			path: "/v1/embeddings",
			a:    `{"model":"m","input":"x","dimensions":256}`,
			b:    `{"model":"m","input":"x","dimensions":1024}`,
		},
		{
			name: "images size",
			path: "/v1/images/generations",
			a:    `{"model":"m","prompt":"x","size":"512x512"}`,
			b:    `{"model":"m","prompt":"x","size":"1024x1024"}`,
		},
		{
			name: "chat seed",
			path: "/v1/chat/completions",
			a:    `{"model":"m","temperature":0,"seed":1,"messages":[]}`,
			b:    `{"model":"m","temperature":0,"seed":2,"messages":[]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hashA, err := responsecache.Hash(tc.path, []byte(tc.a))
			if err != nil {
				t.Fatalf("Hash(a): %v", err)
			}
			hashB, err := responsecache.Hash(tc.path, []byte(tc.b))
			if err != nil {
				t.Fatalf("Hash(b): %v", err)
			}
			if hashA == hashB {
				t.Errorf("different %s values produced the same cache key", tc.name)
			}
		})
	}
}

func TestHashKeepsIntegerPrecision(t *testing.T) {
	a := []byte(`{"model":"m","seed":9007199254740992}`)
	b := []byte(`{"model":"m","seed":9007199254740993}`)

	hashA, err := responsecache.Hash("/v1/chat/completions", a)
	if err != nil {
		t.Fatalf("Hash(a): %v", err)
	}
	hashB, err := responsecache.Hash("/v1/chat/completions", b)
	if err != nil {
		t.Fatalf("Hash(b): %v", err)
	}
	if hashA == hashB {
		t.Error("large integers collapsed through float64 conversion")
	}
}

func TestHashIgnoresStreamFlag(t *testing.T) {
	plain := []byte(`{"model":"m","temperature":0,"messages":[]}`)
	streaming := []byte(`{"model":"m","temperature":0,"messages":[],"stream":true}`)

	hashPlain, err := responsecache.Hash("/v1/chat/completions", plain)
	if err != nil {
		t.Fatalf("Hash(plain): %v", err)
	}
	hashStream, err := responsecache.Hash("/v1/chat/completions", streaming)
	if err != nil {
		t.Fatalf("Hash(stream): %v", err)
	}
	if hashPlain != hashStream {
		t.Error("stream flag changed the cache key for the same response body")
	}
}

func TestEntriesAreScopedToClientKey(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "shared-hash", Model: "m", Modality: "chat", Body: []byte("owner-one"),
	}); err != nil {
		t.Fatalf("Store(1): %v", err)
	}
	if entry, ok, err := cache.Lookup(ctx, 2, "shared-hash"); err != nil || ok {
		t.Fatalf("key 2 read key 1's entry: ok=%v entry=%+v err=%v", ok, entry, err)
	}

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 2, Hash: "shared-hash", Model: "m", Modality: "chat", Body: []byte("owner-two"),
	}); err != nil {
		t.Fatalf("Store(2): %v", err)
	}

	one, ok, err := cache.Lookup(ctx, 1, "shared-hash")
	if err != nil || !ok || string(one.Body) != "owner-one" {
		t.Fatalf("key 1 entry = %+v, ok=%v, err=%v", one, ok, err)
	}
	two, ok, err := cache.Lookup(ctx, 2, "shared-hash")
	if err != nil || !ok || string(two.Body) != "owner-two" {
		t.Fatalf("key 2 entry = %+v, ok=%v, err=%v", two, ok, err)
	}
}

func TestStoreRequiresClientKey(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })

	err := cache.Store(context.Background(), responsecache.Entry{Hash: "h", Model: "m", Body: []byte("x")})
	if err == nil {
		t.Fatal("Store accepted an entry without a client key id")
	}
}

func TestDeletingClientKeyDropsItsCache(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h", Model: "m", Modality: "chat", Body: []byte("x"),
	}); err != nil {
		t.Fatalf("Store: %v", err)
	}
	if _, err := conn.Exec(`DELETE FROM client_keys WHERE id = 1`); err != nil {
		t.Fatalf("delete client key: %v", err)
	}
	if _, ok, err := cache.Lookup(ctx, 1, "h"); err != nil || ok {
		t.Errorf("deleted key's cache entry survived: ok=%v err=%v", ok, err)
	}
}

func TestStoreEvictsOldestRowsWhenRowLimitExceeded(t *testing.T) {
	conn := testDB(t)
	current := now
	cache := responsecache.New(conn, time.Hour, func() time.Time { return current }, responsecache.Limits{MaxRows: 2, MaxBytes: 1 << 20})
	ctx := context.Background()

	for _, hash := range []string{"h1", "h2", "h3"} {
		if err := cache.Store(ctx, responsecache.Entry{
			ClientKeyID: 1, Hash: hash, Model: "m", Modality: "chat", Body: []byte(hash),
		}); err != nil {
			t.Fatalf("Store(%s): %v", hash, err)
		}
		current = current.Add(time.Second)
	}

	if _, ok, _ := cache.Lookup(ctx, 1, "h1"); ok {
		t.Error("oldest entry survived the row limit")
	}
	for _, hash := range []string{"h2", "h3"} {
		if _, ok, _ := cache.Lookup(ctx, 1, hash); !ok {
			t.Errorf("entry %s was evicted, want it kept", hash)
		}
	}
}

func TestStoreEvictsOldestRowsWhenByteLimitExceeded(t *testing.T) {
	conn := testDB(t)
	current := now
	cache := responsecache.New(conn, time.Hour, func() time.Time { return current }, responsecache.Limits{MaxRows: 100, MaxBytes: 10})
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h1", Model: "m", Modality: "chat", Body: []byte("123456"),
	}); err != nil {
		t.Fatalf("Store(h1): %v", err)
	}
	current = current.Add(time.Second)
	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h2", Model: "m", Modality: "chat", Body: []byte("123456"),
	}); err != nil {
		t.Fatalf("Store(h2): %v", err)
	}

	if _, ok, _ := cache.Lookup(ctx, 1, "h1"); ok {
		t.Error("oldest entry survived the byte limit")
	}
	if _, ok, _ := cache.Lookup(ctx, 1, "h2"); !ok {
		t.Error("newest entry was evicted")
	}
}

func TestStoreRefreshUpdatesTheByteBudget(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now }, responsecache.Limits{MaxRows: 10, MaxBytes: 10})
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h1", Model: "m", Modality: "chat", Body: []byte("123456"),
	}); err != nil {
		t.Fatalf("Store(h1 old): %v", err)
	}
	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h1", Model: "m", Modality: "chat", Body: []byte("12"),
	}); err != nil {
		t.Fatalf("Store(h1 new): %v", err)
	}
	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "h2", Model: "m", Modality: "chat", Body: []byte("123456"),
	}); err != nil {
		t.Fatalf("Store(h2): %v", err)
	}

	for _, hash := range []string{"h1", "h2"} {
		if _, ok, _ := cache.Lookup(ctx, 1, hash); !ok {
			t.Errorf("entry %s was evicted; the refreshed body size was not counted", hash)
		}
	}
}

func TestStoreSkipsBodiesLargerThanTheCache(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now }, responsecache.Limits{MaxRows: 10, MaxBytes: 4})
	ctx := context.Background()

	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "big", Model: "m", Modality: "chat", Body: []byte("12345"),
	}); err != nil {
		t.Fatalf("Store(big): %v", err)
	}
	if _, ok, _ := cache.Lookup(ctx, 1, "big"); ok {
		t.Error("a body larger than the whole cache was stored")
	}
}

func TestStoreAndLookupRoundTrip(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()

	body := []byte(`{"id":"chatcmpl-1"}`)
	if err := cache.Store(ctx, responsecache.Entry{
		ClientKeyID: 1, Hash: "hash-1", Model: "m", Modality: "chat", Body: body, PromptTokens: 5, CompletionTokens: 7,
	}); err != nil {
		t.Fatalf("Store: %v", err)
	}

	entry, ok, err := cache.Lookup(ctx, 1, "hash-1")
	if err != nil || !ok {
		t.Fatalf("Lookup = %v, %v", ok, err)
	}
	if string(entry.Body) != string(body) || entry.PromptTokens != 5 || entry.CompletionTokens != 7 {
		t.Errorf("entry = %+v", entry)
	}
	cache.Wait()

	var hits int64
	if err := conn.QueryRow(`SELECT hit_count FROM response_cache WHERE client_key_id = 1 AND hash = 'hash-1'`).Scan(&hits); err != nil {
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
		ClientKeyID: 1, Hash: "hash-exp", Model: "m", Modality: "chat", Body: []byte("x"),
		ExpiresAt: now.Add(-time.Second),
	}); err != nil {
		t.Fatalf("Store: %v", err)
	}
	if _, ok, err := cache.Lookup(ctx, 1, "hash-exp"); err != nil || ok {
		t.Errorf("expired lookup ok=%v err=%v, want a miss", ok, err)
	}
}

func TestStoreRefreshesAnExistingEntry(t *testing.T) {
	conn := testDB(t)
	current := now
	cache := responsecache.New(conn, time.Hour, func() time.Time { return current })
	ctx := context.Background()

	cache.Store(ctx, responsecache.Entry{ClientKeyID: 1, Hash: "h", Model: "m", Modality: "chat", Body: []byte("old")})
	cache.Lookup(ctx, 1, "h")
	current = current.Add(30 * time.Minute)
	cache.Store(ctx, responsecache.Entry{ClientKeyID: 1, Hash: "h", Model: "m", Modality: "chat", Body: []byte("new")})

	entry, ok, _ := cache.Lookup(ctx, 1, "h")
	if !ok || string(entry.Body) != "new" {
		t.Errorf("entry = %+v, want the refreshed body", entry)
	}
	cache.Wait()
	var hits int64
	conn.QueryRow(`SELECT hit_count FROM response_cache WHERE client_key_id = 1 AND hash = 'h'`).Scan(&hits)
	if hits != 2 {
		t.Errorf("hit_count = %d, want 2 preserved across refresh", hits)
	}
}

func TestUsageAndClear(t *testing.T) {
	conn := testDB(t)
	cache := responsecache.New(conn, time.Hour, func() time.Time { return now })
	ctx := context.Background()
	for hash, body := range map[string]string{"a": "abc", "b": "de"} {
		if err := cache.Store(ctx, responsecache.Entry{ClientKeyID: 1, Hash: hash, Model: "m", Modality: "chat", Body: []byte(body)}); err != nil {
			t.Fatalf("Store: %v", err)
		}
	}
	if entries, size, err := cache.Usage(ctx); err != nil || entries != 2 || size != 5 {
		t.Fatalf("Usage = %d, %d, %v, want 2 entries and 5 bytes", entries, size, err)
	}
	if removed, err := cache.Clear(ctx); err != nil || removed != 2 {
		t.Fatalf("Clear = %d, %v, want 2", removed, err)
	}
	if entries, size, err := cache.Usage(ctx); err != nil || entries != 0 || size != 0 {
		t.Errorf("Usage after Clear = %d, %d, %v", entries, size, err)
	}
}
