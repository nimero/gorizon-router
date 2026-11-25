package store_test

import (
	"context"
	"errors"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestProviderBalanceProbeRoundTrip(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	probe := domain.BalanceProbe{
		Path: "/v1/balance", Method: "GET",
		Fields:   domain.BalanceProbeFields{Balance: "data.balance"},
		Currency: "USD",
	}
	id, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "probe", Type: "custom", BaseURL: "https://api.example.com", BalanceProbe: probe, Enabled: true,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}

	providers, err := store.ListProviders(ctx, conn)
	if err != nil {
		t.Fatalf("ListProviders: %v", err)
	}
	if len(providers) != 1 || providers[0].BalanceProbe.Path != "/v1/balance" || providers[0].BalanceProbeJSON == "" {
		t.Fatalf("admin provider probe = %+v, raw=%q", providers, providers[0].BalanceProbeJSON)
	}

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	if len(cfg.Providers) != 1 || cfg.Providers[0].BalanceProbe.Path != "/v1/balance" {
		t.Errorf("hot provider probe = %+v", cfg.Providers)
	}
	if cfg.Providers[0].ID != id {
		t.Errorf("provider id = %d, want %d", cfg.Providers[0].ID, id)
	}

	_, err = store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "bad", Type: "custom", BaseURL: "https://api.example.com",
		BalanceProbe: domain.BalanceProbe{Path: "/v1/balance"},
	})
	if !errors.Is(err, store.ErrInvalidBalanceProbe) {
		t.Errorf("missing fields error = %v", err)
	}
	_, err = store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "cross", Type: "custom", BaseURL: "https://api.example.com",
		BalanceProbe: domain.BalanceProbe{
			Path: "https://other.example/v1/balance", Fields: domain.BalanceProbeFields{Balance: "x"},
		},
	})
	if !errors.Is(err, store.ErrInvalidBalanceProbe) {
		t.Errorf("cross-origin probe error = %v", err)
	}
}
