package store_test

import (
	"context"
	"testing"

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
