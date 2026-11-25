package currency

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
)

// SyncConfig describes one rate source. JSON keeps the existing
// {"base","rates"} body; XML formats use the item and field mapping.
type SyncConfig struct {
	URL       string `json:"url"`
	Format    string `json:"format,omitempty"`
	Base      string `json:"base,omitempty"`
	Item      string `json:"item,omitempty"`
	Code      string `json:"code,omitempty"`
	Rate      string `json:"rate,omitempty"`
	Nominal   string `json:"nominal,omitempty"`
	Direction string `json:"direction,omitempty"`
}

// ParseSyncConfig decodes and validates a currency_sync settings value.
func ParseSyncConfig(raw string) (SyncConfig, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == "null" || text == "{}" {
		return SyncConfig{}, nil
	}
	var cfg SyncConfig
	if err := decodeStrict(text, &cfg); err != nil {
		return SyncConfig{}, fmt.Errorf("parse currency sync: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return SyncConfig{}, err
	}
	return cfg, nil
}

// Validate normalizes the source and fills the built-in CBR and ECB mappings.
func (c *SyncConfig) Validate() error {
	c.URL = strings.TrimSpace(c.URL)
	c.Format = strings.ToLower(strings.TrimSpace(c.Format))
	if c.URL == "" {
		if c.Format != "" && c.Format != "json" {
			return fmt.Errorf("currency sync url is required")
		}
		*c = SyncConfig{}
		return nil
	}
	parsed, err := url.Parse(c.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("currency sync url must be an absolute http or https url")
	}
	if c.Format == "" {
		c.Format = "json"
	}
	switch c.Format {
	case "json":
		return nil
	case "cbr":
		c.Base, c.Item, c.Code, c.Rate, c.Nominal, c.Direction = "RUB", "Valute", "CharCode", "Value", "Nominal", "base_per_unit"
	case "ecb":
		c.Base, c.Item, c.Code, c.Rate, c.Nominal, c.Direction = "EUR", "Cube", "@currency", "@rate", "", "unit_per_base"
	case "xml":
		c.Base = strings.ToUpper(strings.TrimSpace(c.Base))
		c.Item = strings.TrimSpace(c.Item)
		c.Code = strings.TrimSpace(c.Code)
		c.Rate = strings.TrimSpace(c.Rate)
		c.Nominal = strings.TrimSpace(c.Nominal)
		c.Direction = strings.ToLower(strings.TrimSpace(c.Direction))
		if c.Base == "" || c.Item == "" || c.Code == "" || c.Rate == "" {
			return fmt.Errorf("xml currency sync needs base, item, code and rate")
		}
		if c.Direction == "" {
			c.Direction = "base_per_unit"
		}
		if c.Direction != "base_per_unit" && c.Direction != "unit_per_base" {
			return fmt.Errorf("currency sync direction must be base_per_unit or unit_per_base")
		}
	default:
		return fmt.Errorf("currency sync format must be json, cbr, ecb or xml")
	}
	if c.Base != "" && !validCurrency(c.Base) {
		return fmt.Errorf("currency sync base is invalid")
	}
	return nil
}

func validCurrency(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

func decodeStrict(text string, dst any) error {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("unexpected trailing data")
	}
	return nil
}
