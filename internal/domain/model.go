package domain

import "time"

// Model is a row of the models table as the hot path sees it: PublicID is
// what clients request, ModelID is the upstream identifier.
type Model struct {
	ID            int64
	ProviderID    int64
	ModelID       string
	Alias         string
	Modality      Modality
	Modalities    []Modality
	InputPrice    float64
	OutputPrice   float64
	Currency      string
	ContextLength int
	Upstream      UpstreamConfig
	// FirstByte and Retries are set on the copies a combo hands to the
	// dispatcher; zero means the router defaults.
	FirstByte time.Duration
	Retries   int
}

// PublicID returns the alias when set, otherwise the upstream model ID.
func (m Model) PublicID() string {
	if m.Alias != "" {
		return m.Alias
	}
	return m.ModelID
}
