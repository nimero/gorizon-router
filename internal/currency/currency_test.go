package currency_test

import (
	"testing"

	"gorizon-router/internal/currency"
)

func TestConvertToBase(t *testing.T) {
	c, err := currency.New("usd", map[string]float64{"usd": 1, "eur": 1.1, "rub": 0.012})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.Base() != "USD" {
		t.Errorf("base = %q, want USD", c.Base())
	}
	if got := c.Convert(10, "EUR"); got != 11 {
		t.Errorf("10 EUR = %v USD, want 11", got)
	}
	if got := c.Convert(100, "RUB"); got != 1.2 {
		t.Errorf("100 RUB = %v USD, want 1.2", got)
	}
	if got := c.Convert(5, "XYZ"); got != 5 {
		t.Errorf("unknown currency = %v, want passthrough 5", got)
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	if _, err := currency.New("", nil); err == nil {
		t.Error("empty base accepted")
	}
	if _, err := currency.New("USD", map[string]float64{"EUR": 0}); err == nil {
		t.Error("zero rate accepted")
	}
}
