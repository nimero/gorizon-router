package domain

// Model is one normalized model: a row of the models table as the hot path
// sees it. PublicID is the name clients request; ModelID is the upstream
// identifier that the router translates it into.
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
}

// PublicID returns the alias when set, otherwise the upstream model ID.
func (m Model) PublicID() string {
	if m.Alias != "" {
		return m.Alias
	}
	return m.ModelID
}
