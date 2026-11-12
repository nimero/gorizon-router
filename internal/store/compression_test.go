package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestLoadCompressionConfig(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `
		INSERT INTO client_keys (id, name, key_hash, key_prefix, compression_config_json)
		VALUES (1, 'app', 'hash-app', 'sk-grzn-a', '{"max_tokens":100,"keep_last":2,"tool_chars":50}')
	`)

	snap, err := store.LoadSnapshot(ctx, conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	c := cache.New()
	c.Replace(snap)

	key, ok := c.ClientKey("hash-app")
	if !ok {
		t.Fatal("client key missing")
	}
	want := domain.CompressionConfig{MaxTokens: 100, KeepLast: 2, ToolChars: 50}
	if key.Compression != want {
		t.Errorf("compression = %+v, want %+v", key.Compression, want)
	}
}
