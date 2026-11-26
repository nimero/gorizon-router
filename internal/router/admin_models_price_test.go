package router

import (
	"encoding/json"
	"testing"
)

func TestParseRawPriceRejectsNonFiniteInput(t *testing.T) {
	for _, raw := range []string{`"NaN"`, `"nan"`, `"Inf"`, `"Infinity"`, `"+Inf"`, `"1e999"`} {
		if got := parseRawPrice(json.RawMessage(raw)); got != 0 {
			t.Errorf("parseRawPrice(%s) = %v, want 0", raw, got)
		}
	}
	for raw, want := range map[string]float64{`0.5`: 0.5, `"0.25"`: 0.25, `null`: 0} {
		if got := parseRawPrice(json.RawMessage(raw)); got != want {
			t.Errorf("parseRawPrice(%s) = %v, want %v", raw, got, want)
		}
	}
}
