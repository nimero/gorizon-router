package store_test

import (
	"context"
	"errors"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestProxyPoolCRUDImportAndPingData(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{
		Name: "eu-edge", Strategy: "round_robin", HealthCheckURL: "https://example.com/health", CheckIntervalSec: 30,
	})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	updated, err := store.UpdateProxyPool(ctx, conn, poolID, store.ProxyPoolInput{
		Name: "eu-edge-2", Strategy: "random", CheckIntervalSec: 60,
	})
	if err != nil || !updated {
		t.Fatalf("UpdateProxyPool = %v, %v", updated, err)
	}

	proxyID, err := store.AddProxy(ctx, conn, poolID, "socks5://user:pass@10.0.0.1:1080")
	if err != nil {
		t.Fatalf("AddProxy: %v", err)
	}
	added, invalid, err := store.ImportProxies(ctx, conn, poolID, []string{
		"http://10.0.0.2:8080",
		"not-a-proxy",
		"https://user:pass@10.0.0.3:8443",
		"",
	})
	if err != nil {
		t.Fatalf("ImportProxies: %v", err)
	}
	if added != 2 || len(invalid) != 1 || invalid[0] != 2 {
		t.Errorf("import = %d added, %v invalid", added, invalid)
	}

	pools, err := store.ListProxyPools(ctx, conn)
	if err != nil {
		t.Fatalf("ListProxyPools: %v", err)
	}
	if len(pools) != 1 || pools[0].Name != "eu-edge-2" || pools[0].Strategy != "random" || len(pools[0].Proxies) != 3 {
		t.Errorf("pools = %+v", pools)
	}

	if ok, err := store.UpdateProxy(ctx, conn, poolID, proxyID, "http://10.0.0.9:8080", false); err != nil || !ok {
		t.Fatalf("UpdateProxy = %v, %v", ok, err)
	}
	if ok, err := store.UpdateProxy(ctx, conn, 999, proxyID, "http://10.0.0.9:8080", false); err != nil || ok {
		t.Errorf("foreign update = %v, %v", ok, err)
	}
	if ok, err := store.DeleteProxy(ctx, conn, poolID, proxyID, false); err != nil || !ok {
		t.Errorf("DeleteProxy = %v, %v", ok, err)
	}

	if deleted, err := store.DeleteProxyPool(ctx, conn, poolID); err != nil || !deleted {
		t.Errorf("DeleteProxyPool = %v, %v", deleted, err)
	}
}

func TestDeleteProxyGuardsStickyBindings(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{Name: "pool", Strategy: "round_robin", CheckIntervalSec: 30})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	proxyID, err := store.AddProxy(ctx, conn, poolID, "http://10.0.0.1:8080")
	if err != nil {
		t.Fatalf("AddProxy: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (id, name, type, base_url, proxy_pool_id)
		VALUES (1, 'p', 'openai', 'https://api.example', ?)
	`, poolID); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status, sticky_proxy_id)
		VALUES (10, 1, 'k', 'secret', 1, 'active', ?)
	`, proxyID); err != nil {
		t.Fatalf("insert provider key: %v", err)
	}

	if deleted, err := store.DeleteProxy(ctx, conn, poolID, proxyID, false); !errors.Is(err, store.ErrProxyInUseByStickyKey) || deleted {
		t.Fatalf("guarded DeleteProxy = %v, %v, want ErrProxyInUseByStickyKey", deleted, err)
	}
	var sticky *int64
	if err := conn.QueryRowContext(ctx, `SELECT sticky_proxy_id FROM provider_keys WHERE id = 10`).Scan(&sticky); err != nil {
		t.Fatalf("read sticky: %v", err)
	}
	if sticky == nil || *sticky != proxyID {
		t.Fatalf("sticky binding = %v after refused delete", sticky)
	}

	if deleted, err := store.DeleteProxy(ctx, conn, poolID, proxyID, true); err != nil || !deleted {
		t.Fatalf("force DeleteProxy = %v, %v", deleted, err)
	}
	if err := conn.QueryRowContext(ctx, `SELECT sticky_proxy_id FROM provider_keys WHERE id = 10`).Scan(&sticky); err != nil {
		t.Fatalf("read sticky after force: %v", err)
	}
	if sticky != nil {
		t.Errorf("sticky binding = %v after force delete, want NULL", *sticky)
	}
	var proxies int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM proxies WHERE id = ?`, proxyID).Scan(&proxies); err != nil {
		t.Fatalf("count proxies: %v", err)
	}
	if proxies != 0 {
		t.Errorf("proxy rows = %d after force delete", proxies)
	}
}

func TestKillSwitchProviderCannotLoseItsPool(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{Name: "pool", Strategy: "round_robin", CheckIntervalSec: 30})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (id, name, type, base_url, proxy_pool_id)
		VALUES (1, 'p', 'openai', 'https://api.example', ?)
	`, poolID); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `UPDATE providers SET kill_switch = 1 WHERE id = 1`); err != nil {
		t.Fatalf("enable kill switch: %v", err)
	}

	if _, err := conn.ExecContext(ctx, `DELETE FROM proxy_pools WHERE id = ?`, poolID); err == nil {
		t.Fatal("deleting the pool left a kill-switch provider without a pool")
	}
	var linked *int64
	if err := conn.QueryRowContext(ctx, `SELECT proxy_pool_id FROM providers WHERE id = 1`).Scan(&linked); err != nil {
		t.Fatalf("read provider: %v", err)
	}
	if linked == nil || *linked != poolID {
		t.Errorf("provider pool = %v, want %d", linked, poolID)
	}
}

func TestUpdateProxyKeepsStoredPasswordWhenBlank(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{
		Name: "p", Strategy: "round_robin", CheckIntervalSec: 30,
	})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	proxyID, err := store.AddProxy(ctx, conn, poolID, "http://user:secret@10.0.0.1:8080")
	if err != nil {
		t.Fatalf("AddProxy: %v", err)
	}
	if ok, err := store.UpdateProxy(ctx, conn, poolID, proxyID, "http://user@10.0.0.2:8080", true); err != nil || !ok {
		t.Fatalf("UpdateProxy keep = %v, %v", ok, err)
	}
	configs, err := store.LoadProxyState(ctx, conn)
	if err != nil {
		t.Fatalf("LoadProxyState: %v", err)
	}
	if len(configs) != 1 || configs[0].URL != "http://user:secret@10.0.0.2:8080" {
		t.Errorf("configs = %+v, want the stored password preserved", configs)
	}

	if ok, err := store.UpdateProxy(ctx, conn, poolID, proxyID, "http://user@10.0.0.3:8080", false); err != nil || !ok {
		t.Fatalf("UpdateProxy clear = %v, %v", ok, err)
	}
	configs, err = store.LoadProxyState(ctx, conn)
	if err != nil {
		t.Fatalf("LoadProxyState: %v", err)
	}
	if len(configs) != 1 || configs[0].URL != "http://user@10.0.0.3:8080" {
		t.Errorf("configs = %+v, want the password cleared", configs)
	}
}

func TestDeleteProxyPoolGuardsStickyBindings(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{Name: "pool", Strategy: "round_robin", CheckIntervalSec: 30})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	proxyID, err := store.AddProxy(ctx, conn, poolID, "http://10.0.0.1:8080")
	if err != nil {
		t.Fatalf("AddProxy: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO providers (id, name, type, base_url, proxy_pool_id)
		VALUES (1, 'p', 'openai', 'https://api.example', ?)
	`, poolID); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `
		INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status, sticky_proxy_id)
		VALUES (10, 1, 'k', 'secret', 1, 'active', ?)
	`, proxyID); err != nil {
		t.Fatalf("insert provider key: %v", err)
	}

	if deleted, err := store.DeleteProxyPool(ctx, conn, poolID); !errors.Is(err, store.ErrPoolInUseByStickyKey) || deleted {
		t.Fatalf("guarded DeleteProxyPool = %v, %v, want ErrPoolInUseByStickyKey", deleted, err)
	}
}

func TestProxyPoolHealthURLAddsHTTPS(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{
		Name: "short", Strategy: "round_robin", HealthCheckURL: "x.com", CheckIntervalSec: 60,
	})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	pools, err := store.ListProxyPools(ctx, conn)
	if err != nil {
		t.Fatalf("ListProxyPools: %v", err)
	}
	if len(pools) != 1 || pools[0].ID != poolID || pools[0].HealthCheckURL != "https://x.com" {
		t.Fatalf("pools = %+v", pools)
	}
}

func TestDeleteProxyPoolBlocksKillSwitchProvider(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	poolID, err := store.CreateProxyPool(ctx, conn, store.ProxyPoolInput{Name: "guarded", Strategy: "round_robin", CheckIntervalSec: 60})
	if err != nil {
		t.Fatalf("CreateProxyPool: %v", err)
	}
	providerID, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "strict", Type: "custom", BaseURL: "https://example.com",
		ProxyPoolID: &poolID, KillSwitch: true, KeyRotation: domain.RotationRoundRobin, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if _, err := store.DeleteProxyPool(ctx, conn, poolID); !errors.Is(err, store.ErrPoolInUseByKillSwitch) {
		t.Fatalf("delete guarded pool = %v, want ErrPoolInUseByKillSwitch", err)
	}
	off := false
	if updated, err := store.PatchProvider(ctx, conn, providerID, store.ProviderPatch{KillSwitch: &off}); err != nil || !updated {
		t.Fatalf("disarm provider = %v, %v", updated, err)
	}
	if deleted, err := store.DeleteProxyPool(ctx, conn, poolID); err != nil || !deleted {
		t.Errorf("delete after disarm = %v, %v", deleted, err)
	}
}
