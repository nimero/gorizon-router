package domain

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"
)

const (
	defaultBalanceProbeInterval = 10 * time.Minute
	minBalanceProbeInterval     = time.Minute
	maxBalanceProbeInterval     = 24 * time.Hour
)

// BalanceProbeFields maps balance values to JSON paths.
type BalanceProbeFields struct {
	Balance  string `json:"balance,omitempty"`
	Total    string `json:"total,omitempty"`
	Used     string `json:"used,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// BalanceProbe describes how to read an account balance from a provider API.
type BalanceProbe struct {
	Path         string             `json:"path,omitempty"`
	Method       string             `json:"method,omitempty"`
	Fields       BalanceProbeFields `json:"fields,omitempty"`
	Currency     string             `json:"currency,omitempty"`
	Divisor      float64            `json:"divisor,omitempty"`
	Interval     string             `json:"interval,omitempty"`
	AuthHeader   string             `json:"auth_header,omitempty"`
	AuthPrefix   *string            `json:"auth_prefix,omitempty"`
	ExtraHeaders map[string]string  `json:"extra_headers,omitempty"`
}

// balanceProbeWire is the decoding shape. low_balance belonged to a rule that
// was never implemented; stored rows may still carry it, so it is accepted and
// dropped instead of failing the whole probe.
type balanceProbeWire struct {
	BalanceProbe
	LowBalance json.RawMessage `json:"low_balance,omitempty"`
}

// Empty reports whether no probe is configured.
func (p BalanceProbe) Empty() bool { return strings.TrimSpace(p.Path) == "" }

// ParseBalanceProbe decodes a stored or submitted probe. An empty value or {}
// returns a disabled probe.
func ParseBalanceProbe(raw string) (BalanceProbe, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == "null" || text == "{}" {
		return BalanceProbe{}, nil
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	var wire balanceProbeWire
	if err := dec.Decode(&wire); err != nil {
		return BalanceProbe{}, fmt.Errorf("parse balance probe: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return BalanceProbe{}, fmt.Errorf("parse balance probe: unexpected trailing data")
	}
	return wire.BalanceProbe, nil
}

// Validate normalizes the probe and checks paths against the provider origin.
func (p *BalanceProbe) Validate(baseURL string) error {
	p.Path = strings.TrimSpace(p.Path)
	if p.Path == "" {
		*p = BalanceProbe{}
		return nil
	}
	if strings.HasPrefix(p.Path, "http://") || strings.HasPrefix(p.Path, "https://") {
		target, err := url.Parse(p.Path)
		if err != nil || target.Scheme == "" || target.Host == "" {
			return fmt.Errorf("balance probe path must be a URL or an absolute path")
		}
		base, err := url.Parse(strings.TrimSpace(baseURL))
		if err != nil || base.Host == "" {
			return fmt.Errorf("balance probe needs a valid provider base url")
		}
		if !strings.EqualFold(target.Scheme, base.Scheme) || !strings.EqualFold(target.Host, base.Host) {
			return fmt.Errorf("balance probe url must use the provider origin")
		}
		if target.Fragment != "" {
			return fmt.Errorf("balance probe url must not carry a fragment")
		}
	} else if !strings.HasPrefix(p.Path, "/") || strings.Contains(p.Path, "#") {
		return fmt.Errorf("balance probe path must start with /")
	}

	p.Method = strings.ToUpper(strings.TrimSpace(p.Method))
	if p.Method == "" {
		p.Method = "GET"
	}
	if p.Method != "GET" && p.Method != "POST" {
		return fmt.Errorf("balance probe method must be GET or POST")
	}
	if p.Fields.Balance == "" && (p.Fields.Total == "" || p.Fields.Used == "") {
		return fmt.Errorf("balance probe needs a balance path or total and used paths")
	}
	for name, path := range map[string]string{
		"balance": p.Fields.Balance, "total": p.Fields.Total,
		"used": p.Fields.Used, "currency": p.Fields.Currency,
	} {
		if path != "" && !ValidBalancePath(path) {
			return fmt.Errorf("balance probe %s path %q is invalid", name, path)
		}
	}
	p.Currency = NormalizeCurrency(p.Currency)
	if !ValidCurrency(p.Currency) {
		return fmt.Errorf("balance probe currency is invalid")
	}
	if p.Divisor < 0 {
		return fmt.Errorf("balance probe divisor must be positive")
	}
	if p.Divisor == 0 {
		p.Divisor = 1
	}
	if p.Interval == "" {
		p.Interval = defaultBalanceProbeInterval.String()
	}
	interval, err := time.ParseDuration(p.Interval)
	if err != nil || interval < minBalanceProbeInterval || interval > maxBalanceProbeInterval {
		return fmt.Errorf("balance probe interval must be between 1m and 24h")
	}
	p.Interval = interval.String()
	if p.AuthHeader != "" && !ValidHeaderName(p.AuthHeader) {
		return fmt.Errorf("balance probe auth header is not allowed")
	}
	if p.AuthPrefix != nil && !ValidHeaderValue(*p.AuthPrefix) {
		return fmt.Errorf("balance probe auth prefix contains an invalid character")
	}
	if len(p.ExtraHeaders) > 0 {
		headers := make(map[string]string, len(p.ExtraHeaders))
		for name, value := range p.ExtraHeaders {
			name = strings.TrimSpace(name)
			if !ValidHeaderName(name) || !ValidHeaderValue(value) {
				return fmt.Errorf("balance probe extra header %q is invalid", name)
			}
			headers[name] = value
		}
		p.ExtraHeaders = headers
	}
	return nil
}

// IntervalDuration returns the normalized polling interval.
func (p BalanceProbe) IntervalDuration() time.Duration {
	interval, err := time.ParseDuration(p.Interval)
	if err != nil || interval <= 0 {
		return defaultBalanceProbeInterval
	}
	return interval
}

// BalanceProbePreset is a named balance probe offered by the admin UI.
type BalanceProbePreset struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Config      BalanceProbe `json:"config"`
}

// BalanceProbePresets returns the built-in provider probes.
func BalanceProbePresets() []BalanceProbePreset {
	return []BalanceProbePreset{
		{
			ID:          "openrouter",
			Name:        "OpenRouter",
			Description: "Reads the remaining credit from /api/v1/auth/key.",
			Config: BalanceProbe{
				Path: "/api/v1/auth/key", Method: "GET",
				Fields:   BalanceProbeFields{Total: "data.limit", Used: "data.usage"},
				Currency: "USD",
			},
		},
		{
			ID:          "deepseek",
			Name:        "DeepSeek",
			Description: "Reads balance_infos[0] from /user/balance.",
			Config: BalanceProbe{
				Path: "/user/balance", Method: "GET",
				Fields: BalanceProbeFields{
					Balance:  "balance_infos[0].total_balance",
					Currency: "balance_infos[0].currency",
				},
				Currency: "CNY",
			},
		},
	}
}
