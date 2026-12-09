package router

import (
	"net/http"
	"time"

	"gorizon-router/internal/clientip"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/requestid"
	"gorizon-router/internal/requestlog"
)

// logEvent enqueues the async log entry and pushes it to live-tail
// subscribers; neither path blocks the response.
func (s *Server) logEvent(requestID string, key domain.ClientKey, clientIP, requested, modality string, stream bool, d *delivery, status int, cacheHit bool, prompt, completion, saved int64, errMsg string, start time.Time) {
	event := requestlog.Event{
		RequestID:        requestID,
		CreatedAt:        start,
		ClientKeyID:      key.ID,
		ClientKeyName:    key.Name,
		ClientIP:         clientIP,
		ModelRequested:   requested,
		Modality:         modality,
		Stream:           stream,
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
		event.ProviderName = d.provider.Name
		event.ProviderKeyID = d.key.ID
		event.ProviderKeyName = d.key.Name
		event.SubProvider = d.subProvider
		event.ModelUsed = d.model.PublicID()
		event.RouteReason = d.routeReason
		event.FallbackTrail = d.fallbackTrail
		// The logged TTFT is the first generated output of a stream; a plain
		// response arrives whole, so only its duration means something.
		if stream {
			event.TTFTms = d.firstContent.Milliseconds()
		}
		event.Cost = s.cost(d.model, prompt, completion)
	} else if cacheHit {
		// A cache hit costs nothing, but the avoided spend is still useful on
		// the dashboard. Price it with the model the request would have used.
		if attempts := s.attemptsForPrice(requested, nil); len(attempts) > 0 {
			event.SavedCost = s.cost(attempts[0], prompt, completion)
		}
	}
	if s.budget != nil && event.Cost > 0 {
		s.budget.Add(key.ID, event.Cost)
	}
	providerID := int64(0)
	var ttft time.Duration
	if d != nil {
		providerID = d.provider.ID
		ttft = d.ttft
	}
	s.metrics.ObserveRequest(providerID, modality, status, time.Since(start), ttft, prompt, completion, event.Cost)
	if d != nil {
		s.recordCompletion(d.model.ID, completion)
	}
	if s.live != nil {
		s.live.Publish(event)
	}
	if s.logs != nil {
		s.logs.Enqueue(event)
	}
}

// logRejection records a request that failed before any upstream delivery.
func (s *Server) logRejection(key domain.ClientKey, r *http.Request, model, modality string, stream bool, status int, message string, start time.Time) {
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), model, modality, stream, nil, status, false, 0, 0, 0, message, start)
}

// cost prices tokens at the model's per-million rates and converts to the
// configured base currency.
func (s *Server) cost(model domain.Model, prompt, completion int64) float64 {
	s.moneyMu.RLock()
	money := s.money
	s.moneyMu.RUnlock()
	if money == nil {
		return 0
	}
	amount := float64(prompt)*model.InputPrice/1e6 + float64(completion)*model.OutputPrice/1e6
	return money.Convert(amount, model.Currency)
}

// withTrail appends the failed attempts to an error message for the log only.
func withTrail(message, trail string) string {
	if trail == "" {
		return message
	}
	return message + " [attempts: " + trail + "]"
}
