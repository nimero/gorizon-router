package router

import (
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/requestlog"
)

// logEvent enqueues the async log entry; it never blocks the response.
func (s *Server) logEvent(key domain.ClientKey, requested, modality string, d *delivery, status int, cacheHit bool, prompt, completion, saved int64, errMsg string, start time.Time) {
	if s.logs == nil {
		return
	}
	event := requestlog.Event{
		CreatedAt:        start,
		ClientKeyID:      key.ID,
		ClientKeyName:    key.Name,
		ModelRequested:   requested,
		Modality:         modality,
		StatusCode:       status,
		CacheHit:         cacheHit,
		PromptTokens:     prompt,
		CompletionTokens: completion,
		SavedTokens:      saved,
		DurationMs:       time.Since(start).Milliseconds(),
		ErrorMessage:     errMsg,
	}
	if d != nil {
		event.ProviderID = d.provider.ID
		event.ProviderKeyID = d.key.ID
		event.ProviderKeyName = d.key.Name
		event.ModelUsed = d.model.PublicID()
		event.TTFTms = d.ttft.Milliseconds()
		event.Cost = s.cost(d.model, prompt, completion)
	}
	s.logs.Enqueue(event)
}

// cost prices tokens at the model's per-million rates and converts to the
// configured base currency.
func (s *Server) cost(model domain.Model, prompt, completion int64) float64 {
	if s.money == nil {
		return 0
	}
	amount := float64(prompt)*model.InputPrice/1e6 + float64(completion)*model.OutputPrice/1e6
	return s.money.Convert(amount, model.Currency)
}
