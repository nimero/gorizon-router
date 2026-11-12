package store_test

import (
	"context"
	"testing"

	"gorizon-router/internal/store"
)

func TestLoadCurrencyDefaultsToUSD(t *testing.T) {
	conn := migrate(t)

	conv, err := store.LoadCurrency(context.Background(), conn)
	if err != nil {
		t.Fatalf("LoadCurrency: %v", err)
	}
	if conv.Base() != "USD" {
		t.Errorf("base = %q, want USD by default", conv.Base())
	}
}

func TestLoadCurrencyFromSettings(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('currency', '{"base":"EUR","rates":{"USD":0.9}}')`)

	conv, err := store.LoadCurrency(ctx, conn)
	if err != nil {
		t.Fatalf("LoadCurrency: %v", err)
	}
	if conv.Base() != "EUR" {
		t.Errorf("base = %q, want EUR", conv.Base())
	}
	if got := conv.Convert(10, "USD"); got != 9 {
		t.Errorf("10 USD = %v EUR, want 9", got)
	}
}
