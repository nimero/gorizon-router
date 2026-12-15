package domain

// Provider is an upstream AI service as the hot path sees it. The raw
// credentials live in provider_keys; a provider only carries routing facts.
type Provider struct {
	ID                int64
	Name              string
	Type              string
	BaseURL           string
	PriceCurrency     string
	BalanceProbe      BalanceProbe
	ProxyPoolID       *int64 // nil = no proxy pool assigned
	KeyRotation       RotationStrategy
	AuthScheme        AuthScheme // empty = DefaultAuthScheme(Type)
	APIProtocol       APIProtocol
	SupportsResponses bool
	Compat            CompatConfig
	// Priority orders providers that serve the same model name; lower goes first.
	Priority int
}
