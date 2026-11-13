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
	if added != 2 || len(invalid) != 1 {
		t.Errorf("import = %d added, %v invalid", added, invalid)
	}

	pools, err := store.ListProxyPools(ctx, conn)
	if err != nil {
		t.Fatalf("ListProxyPools: %v", err)
	}
	if len(pools) != 1 || pools[0].Name != "eu-edge-2" || pools[0].Strategy != "random" || len(pools[0].Proxies) != 3 {
		t.Errorf("pools = %+v", pools)
	}

	if ok, err := store.UpdateProxy(ctx, conn, poolID, proxyID, "http://10.0.0.9:8080"); err != nil || !ok {
		t.Fatalf("UpdateProxy = %v, %v", ok, err)
	}
	if ok, err := store.UpdateProxy(ctx, conn, 999, proxyID, "http://10.0.0.9:8080"); err != nil || ok {
		t.Errorf("foreign update = %v, %v", ok, err)
	}
	if ok, err := store.DeleteProxy(ctx, conn, poolID, proxyID); err != nil || !ok {
		t.Errorf("DeleteProxy = %v, %v", ok, err)
	}

	if deleted, err := store.DeleteProxyPool(ctx, conn, poolID); err != nil || !deleted {
		t.Errorf("DeleteProxyPool = %v, %v", deleted, err)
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
