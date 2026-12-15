package domain

import "fmt"

// ComboStrategy is how a combo picks among its target models.
type ComboStrategy string

const (
	ComboFallback           ComboStrategy = "fallback"
	ComboWeightedRoundRobin ComboStrategy = "weighted_round_robin"
	ComboLeastLatency       ComboStrategy = "least_latency"
	ComboCheapestFirst      ComboStrategy = "cheapest_first"
	ComboConditional        ComboStrategy = "conditional"
)

// ParseComboStrategy converts stored text into a ComboStrategy.
func ParseComboStrategy(s string) (ComboStrategy, error) {
	switch ComboStrategy(s) {
	case ComboFallback, ComboWeightedRoundRobin, ComboLeastLatency, ComboCheapestFirst, ComboConditional:
		return ComboStrategy(s), nil
	default:
		return "", fmt.Errorf("domain: unknown combo strategy %q", s)
	}
}

// ComboTarget is one model inside a combo. A zero ProviderID matches the
// model on every provider that serves it.
type ComboTarget struct {
	Model      string
	ProviderID int64
	Weight     int
	// TimeoutSeconds and Retries override the combo's failover settings for
	// this step; zero inherits them.
	TimeoutSeconds int
	Retries        int
}

// ComboConfig tunes conditional routing. Zero values disable a condition.
type ComboConfig struct {
	ContextThreshold int64  `json:"context_threshold"`
	LongContextModel string `json:"long_context_model"`
	ImageModel       string `json:"image_model"`
	// FirstByteSeconds is how long a step may stay silent before the combo
	// moves on; Retries is how many more times a step is tried after a 5xx
	// or a connection error. Zero uses the router defaults.
	FirstByteSeconds int `json:"first_byte_seconds,omitempty"`
	Retries          int `json:"retries,omitempty"`
}

const (
	MaxFirstByteSeconds = 600
	MaxRetries          = 5
)

// Combo is a virtual model name routed across target models.
type Combo struct {
	ID       int64
	Name     string
	Strategy ComboStrategy
	Targets  []ComboTarget
	Config   ComboConfig
}
