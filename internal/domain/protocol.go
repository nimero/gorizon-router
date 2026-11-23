package domain

import "fmt"

// APIProtocol is the wire protocol an upstream provider speaks. The client
// protocol follows from the path, so a mismatch is translated.
type APIProtocol string

const (
	// ProtocolOpenAI is the OpenAI Chat Completions wire format.
	ProtocolOpenAI APIProtocol = "openai"
	// ProtocolAnthropic is the Anthropic Messages wire format.
	ProtocolAnthropic APIProtocol = "anthropic"
)

// ParseAPIProtocol converts stored text into an APIProtocol.
func ParseAPIProtocol(s string) (APIProtocol, error) {
	switch APIProtocol(s) {
	case ProtocolOpenAI, ProtocolAnthropic:
		return APIProtocol(s), nil
	default:
		return "", fmt.Errorf("domain: unknown api protocol %q", s)
	}
}

// DefaultAPIProtocol derives the protocol from the legacy provider type, so
// rows created before the column existed keep their behaviour.
func DefaultAPIProtocol(providerType string) APIProtocol {
	if providerType == "anthropic" {
		return ProtocolAnthropic
	}
	return ProtocolOpenAI
}

// Valid reports whether p is a known protocol.
func (p APIProtocol) Valid() bool {
	return p == ProtocolOpenAI || p == ProtocolAnthropic
}
