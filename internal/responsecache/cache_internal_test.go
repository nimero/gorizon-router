package responsecache

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
)

func hitTestCache(t *testing.T) (*Cache, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`
		INSERT INTO client_keys (id, name, key_hash, key_prefix)
		VALUES (1, 'test', 'hash-1', 'sk-grzn-test')
	`); err != nil {
		t.Fatalf("insert client key: %v", err)
	}
	return New(conn, time.Hour, time.Now), conn
}

func TestHitCountIsFlushedInBatches(t *testing.T) {
	cache, conn := hitTestCache(t)
	ctx := context.Background()
	if err := cache.Store(ctx, Entry{ClientKeyID: 1, Hash: "h", Model: "m", Modality: "chat", Body: []byte("x")}); err != nil {
		t.Fatalf("Store: %v", err)
	}

	cache.lastFlush = time.Now()
	if _, ok, err := cache.Lookup(ctx, 1, "h"); err != nil || !ok {
		t.Fatalf("Lookup = %v, %v", ok, err)
	}
	var hits int64
	if err := conn.QueryRow(`SELECT hit_count FROM response_cache WHERE client_key_id = 1 AND hash = 'h'`).Scan(&hits); err != nil {
		t.Fatalf("hit_count: %v", err)
	}
	if hits != 0 {
		t.Errorf("hit_count = %d before the flush, want the hit batched", hits)
	}

	cache.Wait()
	if err := conn.QueryRow(`SELECT hit_count FROM response_cache WHERE client_key_id = 1 AND hash = 'h'`).Scan(&hits); err != nil {
		t.Fatalf("hit_count after Wait: %v", err)
	}
	if hits != 1 {
		t.Errorf("hit_count = %d after Wait, want 1", hits)
	}
}

func TestStoreAsyncAfterWaitIsDropped(t *testing.T) {
	cache, _ := hitTestCache(t)
	cache.Wait()
	cache.StoreAsync(Entry{ClientKeyID: 1, Hash: "late", Model: "m", Body: []byte("x")})
	if got := cache.DroppedStores(); got != 1 {
		t.Errorf("dropped stores after Wait = %d, want 1", got)
	}
}

func TestStoreAsyncDropsWhenTheQueueIsFull(t *testing.T) {
	cache := &Cache{
		storeSlots:    make(chan struct{}, 1),
		asyncMaxBytes: 1024,
		hits:          map[hitKey]int64{},
	}
	cache.storeSlots <- struct{}{}
	cache.StoreAsync(Entry{Body: []byte("x")})
	if got := cache.DroppedStores(); got != 1 {
		t.Errorf("dropped stores = %d, want 1", got)
	}
	if got := cache.storeBytes.Load(); got != 0 {
		t.Errorf("reserved bytes = %d, want the rejected reservation rolled back", got)
	}
}
