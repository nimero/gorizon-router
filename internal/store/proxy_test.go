package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/store"
)

// The proxy topology and provider routing facts load together: pools join
// their strategy onto every proxy, providers carry their pool pointer, and
// provider keys carry their sticky binding.
func TestLoadProxyStateAndProviderRouting(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO proxy_pools (id, name, strategy) VALUES (1, 'pool', 'round_robin')`)
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol) VALUES (1, 1, 'http://proxy-1:8080', 'http')`)
	exec(t, conn, `INSERT INTO proxies (id, pool_id, url, protocol) VALUES (2, 1, 'socks5://proxy-2:1080', 'socks5')`)

	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, proxy_pool_id, kill_switch) VALUES (1, 'ds', 'openai', 'https://api.ds', 1, 1)`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (2, 'plain', 'openai', 'https://api.plain')`)
	exec(t, conn, `INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, sticky_proxy_id) VALUES (1, 1, 'sub', 'sk-1', 2)`)

	configs, err := store.LoadProxyState(ctx, conn)
	if err != nil {
		t.Fatalf("LoadProxyState: %v", err)
	}
	if len(configs) != 2 {
		t.Fatalf("configs = %d, want 2", len(configs))
	}
	if configs[0].Strategy != "round_robin" || configs[0].Protocol != proxy.ProtocolHTTP || configs[0].PoolID != 1 {
		t.Errorf("config 0 = %+v", configs[0])
	}
	if configs[1].Protocol != proxy.ProtocolSOCKS5 {
		t.Errorf("config 1 protocol = %s, want socks5", configs[1].Protocol)
	}

	snap, err := store.LoadSnapshot(ctx, conn)
	if err != nil {
		t.Fatalf("LoadSnapshot: %v", err)
	}
	c := cache.New()
	c.Replace(snap)

	withPool, ok := c.Provider(1)
	if !ok {
		t.Fatal("provider 1 not found")
	}
	if withPool.ProxyPoolID == nil || *withPool.ProxyPoolID != 1 {
		t.Errorf("provider 1 ProxyPoolID = %v, want 1", withPool.ProxyPoolID)
	}
	if plain, ok := c.Provider(2); !ok || plain.ProxyPoolID != nil {
		t.Errorf("provider 2 = %+v, want no pool", plain)
	}

	keys := c.ProviderKeys(1)
	if len(keys) != 1 {
		t.Fatalf("provider 1 keys = %d, want 1", len(keys))
	}
	if keys[0].StickyProxyID == nil || *keys[0].StickyProxyID != 2 {
		t.Errorf("key StickyProxyID = %v, want 2", keys[0].StickyProxyID)
	}
}
