package store_test

import (
	"context"
	"errors"
	"testing"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

func TestEffectiveCurrencyInheritsProviderThenBase(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('currency', '{"base":"USD","rates":{}}')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, price_currency) VALUES (1, 'rub', 'custom', 'https://rub.example', 'RUB')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url, price_currency) VALUES (2, 'plain', 'custom', 'https://plain.example', '')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency) VALUES (1, 1, 'inherits', 'chat', '')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency) VALUES (2, 1, 'explicit', 'chat', 'EUR')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency) VALUES (3, 2, 'base', 'chat', '')`)

	cfg, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		t.Fatalf("LoadHotConfig: %v", err)
	}
	got := map[string]string{}
	for _, model := range cfg.Models {
		got[model.ModelID] = model.Currency
	}
	if got["inherits"] != "RUB" {
		t.Errorf("inherited currency = %q, want RUB", got["inherits"])
	}
	if got["explicit"] != "EUR" {
		t.Errorf("explicit currency = %q, want EUR", got["explicit"])
	}
	if got["base"] != "USD" {
		t.Errorf("base currency = %q, want USD", got["base"])
	}
}

func TestProviderAndModelCurrencyValidation(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()

	_, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "bad", Type: "custom", BaseURL: "https://bad.example", PriceCurrency: "rubles",
	})
	if !errors.Is(err, store.ErrInvalidCurrency) {
		t.Fatalf("invalid provider currency error = %v", err)
	}
	id, err := store.CreateProvider(ctx, conn, store.ProviderInput{
		Name: "good", Type: "custom", BaseURL: "https://good.example", PriceCurrency: "rub",
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	var priceCurrency string
	if err := conn.QueryRow(`SELECT price_currency FROM providers WHERE id = ?`, id).Scan(&priceCurrency); err != nil {
		t.Fatalf("read provider: %v", err)
	}
	if priceCurrency != "RUB" {
		t.Errorf("price_currency = %q, want RUB", priceCurrency)
	}

	if _, err := store.CreateModel(ctx, conn, id, store.ModelInput{
		ModelID: "bad", Modality: domain.ModalityChat, Currency: "US",
	}); !errors.Is(err, store.ErrInvalidCurrency) {
		t.Fatalf("invalid model currency error = %v", err)
	}
	modelID, err := store.CreateModel(ctx, conn, id, store.ModelInput{
		ModelID: "inherits", Modality: domain.ModalityChat, Currency: "",
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	var currency string
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = ?`, modelID).Scan(&currency); err != nil {
		t.Fatalf("read model: %v", err)
	}
	if currency != "" {
		t.Errorf("model currency = %q, want empty inheritance", currency)
	}
}

func TestResetProviderModelsCurrencyScope(t *testing.T) {
	conn := logDB(t)
	ctx := context.Background()
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (1, 'one', 'custom', 'https://one.example')`)
	exec(t, conn, `INSERT INTO providers (id, name, type, base_url) VALUES (2, 'two', 'custom', 'https://two.example')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency, price_source) VALUES (1, 1, 'synced', 'chat', 'RUB', 'sync')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency, price_source) VALUES (2, 1, 'manual', 'chat', 'EUR', 'manual')`)
	exec(t, conn, `INSERT INTO models (id, provider_id, model_id, modality, currency, price_source) VALUES (3, 2, 'other', 'chat', 'RUB', 'sync')`)

	updated, err := store.ResetProviderModelsCurrency(ctx, conn, 1, "sync")
	if err != nil || updated != 1 {
		t.Fatalf("sync reset = %d, %v, want 1", updated, err)
	}
	var synced, manual, other string
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = 1`).Scan(&synced); err != nil {
		t.Fatalf("read synced: %v", err)
	}
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = 2`).Scan(&manual); err != nil {
		t.Fatalf("read manual: %v", err)
	}
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = 3`).Scan(&other); err != nil {
		t.Fatalf("read other: %v", err)
	}
	if synced != "" || manual != "EUR" || other != "RUB" {
		t.Errorf("after sync reset synced=%q manual=%q other=%q", synced, manual, other)
	}

	updated, err = store.ResetProviderModelsCurrency(ctx, conn, 1, "all")
	if err != nil || updated != 2 {
		t.Fatalf("all reset = %d, %v, want 2", updated, err)
	}
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = 2`).Scan(&manual); err != nil {
		t.Fatalf("read manual after all: %v", err)
	}
	if err := conn.QueryRow(`SELECT currency FROM models WHERE id = 3`).Scan(&other); err != nil {
		t.Fatalf("read other after all: %v", err)
	}
	if manual != "" || other != "RUB" {
		t.Errorf("after all reset manual=%q other=%q", manual, other)
	}

	if _, err := store.ResetProviderModelsCurrency(ctx, conn, 1, "bogus"); err == nil {
		t.Error("invalid reset scope accepted")
	}
}
