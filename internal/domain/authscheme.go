package domain

import "fmt"

// AuthScheme is how a provider key is attached to an upstream request.
type AuthScheme string

const (
	AuthBearer      AuthScheme = "bearer"
	AuthXAPIKey     AuthScheme = "x-api-key"
	AuthXGoogAPIKey AuthScheme = "x-goog-api-key"
	AuthNone        AuthScheme = "none"
)

// ParseAuthScheme converts stored text into an AuthScheme.
func ParseAuthScheme(s string) (AuthScheme, error) {
	switch AuthScheme(s) {
	case AuthBearer, AuthXAPIKey, AuthXGoogAPIKey, AuthNone:
		return AuthScheme(s), nil
	default:
		return "", fmt.Errorf("domain: unknown auth scheme %q", s)
	}
}

// DefaultAuthScheme is the header scheme a provider type uses when no explicit
// scheme is configured. Existing rows keep working without a migration.
func DefaultAuthScheme(providerType string) AuthScheme {
	switch providerType {
	case "anthropic":
		return AuthXAPIKey
	case "gemini":
		return AuthXGoogAPIKey
	case "ollama":
		return AuthNone
	default:
		return AuthBearer
	}
}

// DefaultAuthSchemeForProtocol picks the auth header from the upstream wire
// protocol, not the provider type: an OpenAI-compatible proxy of Anthropic
// still expects Bearer.
func DefaultAuthSchemeForProtocol(providerType string, protocol APIProtocol) AuthScheme {
	if protocol == ProtocolAnthropic {
		return AuthXAPIKey
	}
	if providerType == "gemini" {
		return AuthXGoogAPIKey
	}
	if providerType == "ollama" {
		return AuthNone
	}
	return AuthBearer
}
