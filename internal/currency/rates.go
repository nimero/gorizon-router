package currency

import "strings"

// Rates returns a copy of the rate table.
func (c *Converter) Rates() map[string]float64 {
	copied := make(map[string]float64, len(c.rates))
	for code, rate := range c.rates {
		copied[code] = rate
	}
	return copied
}

// Rate returns the base units one unit of code costs.
func (c *Converter) Rate(code string) (float64, bool) {
	rate, ok := c.rates[strings.ToUpper(strings.TrimSpace(code))]
	return rate, ok
}
