package domain

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CompatConfig describes how one provider differs from the OpenAI wire format.
// It is decoded once when the provider snapshot is loaded, not per request.
type CompatConfig struct {
	StripFields           []string          `json:"strip_fields,omitempty"`
	RenameFields          map[string]string `json:"rename_fields,omitempty"`
	RoleMapping           map[string]string `json:"role_mapping,omitempty"`
	MergeConsecutiveRoles bool              `json:"merge_consecutive_roles,omitempty"`
	StripEmptyToolContent bool              `json:"strip_empty_tool_content,omitempty"`
	AuthHeader            string            `json:"auth_header,omitempty"`
	AuthPrefix            *string           `json:"auth_prefix,omitempty"`
	ExtraHeaders          map[string]string `json:"extra_headers,omitempty"`
	EndpointOverrides     map[string]string `json:"endpoint_overrides,omitempty"`
	// SessionHeader keeps a conversation on one backend. The router fills it when the
	// client did not, so combo callers need not know the provider.
	SessionHeader string `json:"session_header,omitempty"`
}

// BodyEmpty reports whether the config changes a request body.
func (c CompatConfig) BodyEmpty() bool {
	return len(c.StripFields) == 0 && len(c.RenameFields) == 0 && len(c.RoleMapping) == 0 &&
		!c.MergeConsecutiveRoles && !c.StripEmptyToolContent
}

// Empty reports whether the config changes anything.
func (c CompatConfig) Empty() bool {
	return c.BodyEmpty() && c.AuthHeader == "" && c.AuthPrefix == nil &&
		len(c.ExtraHeaders) == 0 && len(c.EndpointOverrides) == 0 && c.SessionHeader == ""
}

// Auth returns the custom header and value for a provider key. It reports
// false when the provider should use its normal auth scheme.
func (c CompatConfig) Auth(secret string) (string, string, bool) {
	if c.AuthHeader == "" && c.AuthPrefix == nil {
		return "", "", false
	}
	header := c.AuthHeader
	if header == "" {
		header = "Authorization"
	}
	prefix := "Bearer "
	if c.AuthPrefix != nil {
		prefix = *c.AuthPrefix
	}
	return header, prefix + secret, true
}

// UpstreamPath applies an exact endpoint override.
func (c CompatConfig) UpstreamPath(path string) string {
	if override, ok := c.EndpointOverrides[path]; ok {
		return override
	}
	return path
}

// ParseCompat decodes and validates a stored compatibility profile. An empty
// string, null and {} are valid empty profiles.
func ParseCompat(raw string) (CompatConfig, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == "null" || text == "{}" {
		return CompatConfig{}, nil
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	var cfg CompatConfig
	if err := dec.Decode(&cfg); err != nil {
		return CompatConfig{}, fmt.Errorf("parse compat config: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return CompatConfig{}, fmt.Errorf("parse compat config: unexpected trailing data")
	}
	if err := cfg.Validate(); err != nil {
		return CompatConfig{}, err
	}
	return cfg, nil
}

// Validate normalizes names and rejects values that would be ignored or unsafe.
func (c *CompatConfig) Validate() error {
	strip := make([]string, 0, len(c.StripFields))
	stripped := make(map[string]bool, len(c.StripFields))
	for _, field := range c.StripFields {
		field = strings.TrimSpace(field)
		if field == "" {
			return fmt.Errorf("compat strip field is empty")
		}
		if stripped[field] {
			continue
		}
		stripped[field] = true
		strip = append(strip, field)
	}
	c.StripFields = strip

	if len(c.RenameFields) > 0 {
		renamed := make(map[string]string, len(c.RenameFields))
		targets := make(map[string]bool, len(c.RenameFields))
		for old, next := range c.RenameFields {
			old = strings.TrimSpace(old)
			next = strings.TrimSpace(next)
			if old == "" || next == "" {
				return fmt.Errorf("compat rename field is empty")
			}
			if old == next {
				return fmt.Errorf("compat rename %q points to itself", old)
			}
			if stripped[old] {
				return fmt.Errorf("compat field %q is both stripped and renamed", old)
			}
			if stripped[next] {
				return fmt.Errorf("compat rename target %q is stripped", next)
			}
			if targets[next] {
				return fmt.Errorf("compat rename target %q is used more than once", next)
			}
			if _, chained := c.RenameFields[next]; chained {
				return fmt.Errorf("compat rename target %q is also renamed", next)
			}
			targets[next] = true
			renamed[old] = next
		}
		c.RenameFields = renamed
	}

	if len(c.RoleMapping) > 0 {
		roles := make(map[string]string, len(c.RoleMapping))
		for from, to := range c.RoleMapping {
			from = strings.TrimSpace(from)
			to = strings.TrimSpace(to)
			if from == "" || to == "" {
				return fmt.Errorf("compat role mapping is empty")
			}
			roles[from] = to
		}
		c.RoleMapping = roles
	}

	if c.AuthHeader != "" {
		if !validHeaderName(c.AuthHeader) || compatForbiddenHeader(c.AuthHeader) {
			return fmt.Errorf("compat auth header %q is not allowed", c.AuthHeader)
		}
	}
	if c.AuthPrefix != nil && !validHeaderValue(*c.AuthPrefix) {
		return fmt.Errorf("compat auth prefix contains an invalid character")
	}

	if len(c.ExtraHeaders) > 0 {
		extra := make(map[string]string, len(c.ExtraHeaders))
		for name, value := range c.ExtraHeaders {
			name = strings.TrimSpace(name)
			if !validHeaderName(name) || compatForbiddenHeader(name) {
				return fmt.Errorf("compat extra header %q is not allowed", name)
			}
			if !validHeaderValue(value) {
				return fmt.Errorf("compat extra header %q contains an invalid character", name)
			}
			extra[name] = value
		}
		c.ExtraHeaders = extra
	}

	if c.SessionHeader != "" {
		c.SessionHeader = strings.TrimSpace(c.SessionHeader)
		if !validHeaderName(c.SessionHeader) || compatForbiddenHeader(c.SessionHeader) {
			return fmt.Errorf("compat session header %q is not allowed", c.SessionHeader)
		}
	}

	if len(c.EndpointOverrides) > 0 {
		overrides := make(map[string]string, len(c.EndpointOverrides))
		for from, to := range c.EndpointOverrides {
			from = strings.TrimSpace(from)
			to = strings.TrimSpace(to)
			if !validCompatPath(from) {
				return fmt.Errorf("compat endpoint override %q must be an absolute path", from)
			}
			if !validCompatPath(to) {
				return fmt.Errorf("compat endpoint target %q must be an absolute path", to)
			}
			overrides[from] = to
		}
		c.EndpointOverrides = overrides
	}

	return nil
}

func compatForbiddenHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
		"Host", "Content-Length", "Set-Cookie":
		return true
	default:
		return false
	}
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			continue
		}
		if !strings.ContainsRune("!#$%&'*+-.^_`|~", rune(c)) {
			return false
		}
	}
	return true
}

func validHeaderValue(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == '\t' {
			continue
		}
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

func validCompatPath(path string) bool {
	if path == "" || !strings.HasPrefix(path, "/") {
		return false
	}
	if strings.ContainsAny(path, "?#") {
		return false
	}
	for _, r := range path {
		if r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

// ValidHeaderName reports whether a custom header may be sent upstream.
func ValidHeaderName(name string) bool {
	return validHeaderName(name) && !compatForbiddenHeader(name)
}

// ValidHeaderValue rejects control characters in a custom header value.
func ValidHeaderValue(value string) bool {
	return validHeaderValue(value)
}

// CompatPreset is a named compatibility profile offered by the admin UI.
type CompatPreset struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Config      CompatConfig `json:"config"`
}

// CompatPresets returns the built-in profiles. They are starting points, not
// a statement that every model on the provider needs the same workarounds.
func CompatPresets() []CompatPreset {
	return []CompatPreset{
		{
			ID:          "openai",
			Name:        "OpenAI",
			Description: "No compatibility changes.",
			Config:      CompatConfig{},
		},
		{
			ID:          "mistral",
			Name:        "Mistral",
			Description: "Maps developer to system, merges consecutive roles and drops fields Mistral rejects.",
			Config: CompatConfig{
				StripFields:           []string{"store", "stream_options"},
				RenameFields:          map[string]string{"max_completion_tokens": "max_tokens"},
				RoleMapping:           map[string]string{"developer": "system"},
				MergeConsecutiveRoles: true,
				StripEmptyToolContent: true,
			},
		},
		{
			ID:          "deepseek",
			Name:        "DeepSeek",
			Description: "Uses max_tokens, maps developer to system and drops OpenAI-only fields.",
			Config: CompatConfig{
				StripFields:           []string{"store", "stream_options"},
				RenameFields:          map[string]string{"max_completion_tokens": "max_tokens"},
				RoleMapping:           map[string]string{"developer": "system"},
				StripEmptyToolContent: true,
			},
		},
		{
			ID:          "gemini",
			Name:        "Gemini",
			Description: "Maps the OpenAI paths onto the compatibility base under /v1beta/openai.",
			Config: CompatConfig{
				EndpointOverrides: map[string]string{
					"/v1/chat/completions": "/chat/completions",
					"/v1/embeddings":       "/embeddings",
					"/v1/models":           "/models",
				},
			},
		},
		{
			ID:          "opencode-go",
			Name:        "OpenCode Go",
			Description: "Sends a stable client user agent and an x-opencode-session per conversation.",
			Config: CompatConfig{
				ExtraHeaders:  map[string]string{"User-Agent": "gorizon-router/0.1.0"},
				SessionHeader: "x-opencode-session",
			},
		},
		{
			ID:          "openrouter",
			Name:        "OpenRouter",
			Description: "Adds the attribution headers OpenRouter recommends.",
			Config: CompatConfig{
				ExtraHeaders: map[string]string{
					"HTTP-Referer": "https://github.com/nimero/gorizon-router",
					"X-Title":      "gorizon-router",
				},
			},
		},
	}
}
