package currency

// Rates returns a copy of the rate table.
func (c *Converter) Rates() map[string]float64 {
	copied := make(map[string]float64, len(c.rates))
	for code, rate := range c.rates {
		copied[code] = rate
	}
	return copied
}
