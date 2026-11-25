package store_test

import (
	"context"
	"testing"
	"time"

	"gorizon-router/internal/currency"
	"gorizon-router/internal/store"
)

func TestSaveCurrencyRoundTrip(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	conv, err := currency.New("EUR", map[string]float64{"USD": 0.9})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	if err := store.SaveCurrency(ctx, conn, conv); err != nil {
		t.Fatalf("SaveCurrency: %v", err)
	}

	loaded, err := store.LoadCurrency(ctx, conn)
	if err != nil {
		t.Fatalf("LoadCurrency: %v", err)
	}
	if loaded.Base() != "EUR" || loaded.Convert(10, "USD") != 9 {
		t.Errorf("loaded = %s, rate 0.9; want EUR", loaded.Base())
	}

	if err := store.SaveCurrency(ctx, conn, conv); err != nil {
		t.Fatalf("second SaveCurrency: %v", err)
	}
}

func TestSaveCurrencySyncStoresTimestamp(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()
	conv, err := currency.New("USD", map[string]float64{"EUR": 1.1})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	at := time.Date(2026, 11, 25, 10, 30, 0, 0, time.UTC)
	if err := store.SaveCurrencySync(ctx, conn, conv, at); err != nil {
		t.Fatalf("SaveCurrencySync: %v", err)
	}
	raw, err := store.GetSetting(ctx, conn, "currency_sync_at")
	if err != nil {
		t.Fatalf("GetSetting: %v", err)
	}
	if raw != "1795602600" {
		t.Errorf("currency_sync_at = %q, want the unix timestamp", raw)
	}
}
