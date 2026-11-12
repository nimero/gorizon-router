// Package currency converts amounts into the configured base currency.
package currency

import (
	"fmt"
	"strings"
)

// Converter holds how many base units one unit of each currency costs.
type Converter struct {
	base  string
	rates map[string]float64
}

// New builds a converter. A missing base rate is added as 1.
func New(base string, rates map[string]float64) (*Converter, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	if base == "" {
		return nil, fmt.Errorf("currency: empty base currency")
	}
	copied := make(map[string]float64, len(rates)+1)
	for code, rate := range rates {
		if rate <= 0 {
			return nil, fmt.Errorf("currency: non-positive rate for %q", code)
		}
		copied[strings.ToUpper(code)] = rate
	}
	copied[base] = 1
	return &Converter{base: base, rates: copied}, nil
}

// Convert returns amount in the base currency. An unknown currency passes
// through unchanged, so one bad setting cannot zero out billing.
func (c *Converter) Convert(amount float64, from string) float64 {
	if amount == 0 {
		return 0
	}
	rate, ok := c.rates[strings.ToUpper(from)]
	if !ok {
		return amount
	}
	return amount * rate
}

// Base returns the base currency code.
func (c *Converter) Base() string { return c.base }
