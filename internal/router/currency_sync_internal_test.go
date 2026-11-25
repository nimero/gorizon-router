package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorizon-router/internal/currency"
	"gorizon-router/internal/domain"
)

func TestCurrencySyncReplacesTheLiveConverter(t *testing.T) {
	old, err := currency.New("USD", map[string]float64{"EUR": 1})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	server := &Server{money: old}
	syncSource := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"base":"USD","rates":{"EUR":2}}`))
	}))
	defer syncSource.Close()

	syncer := currency.NewSyncer(syncSource.Client(), func(context.Context) (currency.SyncConfig, error) {
		return currency.SyncConfig{URL: syncSource.URL, Format: "json"}, nil
	}, time.Hour, server.CurrencyBase, func(_ context.Context, converter *currency.Converter, _ time.Time) error {
		server.SetCurrency(converter)
		return nil
	})
	if err := syncer.SyncOnce(context.Background()); err != nil {
		t.Fatalf("SyncOnce: %v", err)
	}
	model := domain.Model{InputPrice: 1, Currency: "EUR"}
	if got := server.cost(model, 1_000_000, 0); got != 2 {
		t.Errorf("cost after live sync = %v USD, want 2", got)
	}
}
