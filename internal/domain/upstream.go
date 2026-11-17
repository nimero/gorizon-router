package domain

import (
	"encoding/json"
	"fmt"
	"strings"
)

// UpstreamConfig is an aggregator's sub-provider policy, injected as the
// "provider" object (OpenRouter) or as extra body/headers for other gateways.
type UpstreamConfig struct {
	Order          []string          `json:"order,omitempty"`
	Ignore         []string          `json:"ignore,omitempty"`
	AllowFallbacks *bool             `json:"allow_fallbacks,omitempty"`
	Quantizations  []string          `json:"quantizations,omitempty"`
	Sort           string            `json:"sort,omitempty"`
	ExtraBody      map[string]any    `json:"extra_body,omitempty"`
	ExtraHeaders   map[string]string `json:"extra_headers,omitempty"`
}

// Empty reports whether the policy changes nothing.
func (c UpstreamConfig) Empty() bool {
	return len(c.Order) == 0 && len(c.Ignore) == 0 && c.AllowFallbacks == nil &&
		len(c.Quantizations) == 0 && c.Sort == "" && len(c.ExtraBody) == 0 && len(c.ExtraHeaders) == 0
}

// ParseUpstreamConfig decodes and validates a stored policy. An empty string
// is a valid empty policy.
func ParseUpstreamConfig(raw string) (UpstreamConfig, error) {
	if strings.TrimSpace(raw) == "" {
		return UpstreamConfig{}, nil
	}
	var cfg UpstreamConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return UpstreamConfig{}, fmt.Errorf("parse upstream config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return UpstreamConfig{}, err
	}
	return cfg, nil
}

// Validate rejects values a provider would ignore in a confusing way.
func (c *UpstreamConfig) Validate() error {
	c.Order = cleanList(c.Order)
	c.Ignore = cleanList(c.Ignore)
	c.Quantizations = cleanList(c.Quantizations)
	switch c.Sort {
	case "", "price", "throughput", "latency":
	default:
		return fmt.Errorf("upstream sort must be price, throughput or latency")
	}
	for name, value := range c.ExtraHeaders {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("upstream extra header name is empty")
		}
		if strings.ContainsAny(name, "\r\n:") || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("upstream extra header %q contains an invalid character", name)
		}
	}
	return nil
}

func cleanList(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

// ProviderObject builds the "provider" JSON object for OpenRouter-style APIs.
func (c UpstreamConfig) ProviderObject() map[string]any {
	object := map[string]any{}
	if len(c.Order) > 0 {
		object["order"] = c.Order
	}
	if len(c.Ignore) > 0 {
		object["ignore"] = c.Ignore
	}
	if c.AllowFallbacks != nil {
		object["allow_fallbacks"] = *c.AllowFallbacks
	}
	if len(c.Quantizations) > 0 {
		object["quantizations"] = c.Quantizations
	}
	if c.Sort != "" {
		object["sort"] = c.Sort
	}
	return object
}
