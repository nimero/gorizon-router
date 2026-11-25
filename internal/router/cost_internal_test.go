package router

import (
	"math"
	"testing"

	"gorizon-router/internal/currency"
	"gorizon-router/internal/domain"
)

func TestCostUsesTheEffectiveModelCurrency(t *testing.T) {
	money, err := currency.New("USD", map[string]float64{"RUB": 0.01})
	if err != nil {
		t.Fatalf("currency.New: %v", err)
	}
	server := &Server{money: money}
	model := domain.Model{InputPrice: 1, OutputPrice: 0, Currency: "RUB"}
	got := server.cost(model, 7_000_000, 0)
	if math.Abs(got-0.07) > 1e-12 {
		t.Errorf("cost = %v USD, want 0.07", got)
	}
}
