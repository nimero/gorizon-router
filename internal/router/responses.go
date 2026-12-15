package router

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"gorizon-router/internal/clientip"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/requestid"
)

// handleResponses serves POST /v1/responses: untouched for Responses providers,
// translated through Chat Completions for the rest.
func (s *Server) handleResponses(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	modality := "chat"
	body, shape, cleanup, err := readBody(r, s.bodyLimiter)
	defer cleanup()
	shape.ClientPath = "/v1/responses"
	shape.ClientProtocol = domain.ProtocolOpenAI
	if err != nil {
		if errors.Is(err, errServerBusy) {
			w.Header().Set("Retry-After", "1")
			s.logRejection(key, r, "", modality, false, http.StatusServiceUnavailable, err.Error(), start)
			writeError(w, http.StatusServiceUnavailable, "server_busy", "the server is buffering too many request bodies")
			return
		}
		s.logRejection(key, r, "", modality, false, http.StatusBadRequest, err.Error(), start)
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if shape.Model == "" {
		s.logRejection(key, r, "", modality, shape.Stream, http.StatusBadRequest, "model is required", start)
		writeError(w, http.StatusBadRequest, "invalid_request", "model is required")
		return
	}
	if !s.allowsModel(key, shape.Model) {
		s.logRejection(key, r, shape.Model, modality, shape.Stream, http.StatusForbidden, "this key may not call "+shape.Model, start)
		writeError(w, http.StatusForbidden, "model_not_allowed", "this key may not call "+shape.Model)
		return
	}

	attempts := s.attemptsFor(shape.Model, shape.Raw)
	if len(attempts) == 0 {
		s.logRejection(key, r, shape.Model, modality, shape.Stream, http.StatusNotFound, "model "+shape.Model+" not found", start)
		writeError(w, http.StatusNotFound, "model_not_found", "model "+shape.Model+" not found")
		return
	}

	delivery, tries, trail, err := s.dispatch(r, body, shape, attempts)
	if err != nil {
		status := statusForError(err)
		s.setDispatchDiagnostics(w, tries)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, nil, status, false, 0, 0, 0, withTrail(err.Error(), trail), start)
		s.writeDispatchError(w, err, status)
		return
	}
	if err := s.translateResponses(delivery, shape); err != nil {
		delivery.cancel()
		delivery.resp.Body.Close()
		s.prepareDiagnostics(w, delivery, tries, "miss", shape.Stream)
		s.diagnosticCost(w, delivery, 0, 0, false)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, nil, http.StatusBadGateway, false, 0, 0, 0, err.Error(), start)
		writeError(w, http.StatusBadGateway, "translation_failed", "could not translate the upstream response")
		return
	}
	defer delivery.cancel()
	defer func() { delivery.resp.Body.Close() }()
	delivery.routeReason = s.routeReason(shape.Model, shape.Raw, delivery.model)
	s.prepareDiagnostics(w, delivery, tries, "miss", shape.Stream)

	var prompt, completion int64
	if shape.Stream {
		observed := newUsageReader(delivery.resp.Body, modality)
		observed.since = start
		observed.observe(delivery.first)
		delivery.resp.Body = observed
		_ = writeResponse(w, delivery.resp, delivery.first)
		prompt, completion = observed.Tokens()
		delivery.firstContent = observed.FirstContent()
		if provider := observed.Provider(); provider != "" {
			delivery.subProvider = provider
		}
		estimated, _ := fillPrompt(modality, delivery.resp.StatusCode, shape.Raw, prompt, completion)
		s.diagnosticCost(w, delivery, estimated, completion, true)
	} else if strings.HasPrefix(delivery.resp.Header.Get("Content-Type"), "application/json") {
		var sub string
		prompt, completion, sub = s.writeMeasured(w, delivery.resp, modality,
			func(prompt, completion int64) { s.diagnosticCost(w, delivery, prompt, completion, false) })
		delivery.subProvider = sub
	} else {
		s.diagnosticCost(w, delivery, 0, 0, false)
		_ = writeResponse(w, delivery.resp, delivery.first)
	}
	if delivery.usage != nil {
		if translatedPrompt, translatedCompletion := delivery.usage(); translatedPrompt > 0 || translatedCompletion > 0 {
			prompt, completion = translatedPrompt, translatedCompletion
		}
	}
	prompt, completion = fillPrompt(modality, delivery.resp.StatusCode, shape.Raw, prompt, completion)
	if s.limits != nil {
		s.limits.RecordTokens(key.ID, prompt+completion)
	}
	s.quotas.Record(delivery.key.ID, prompt+completion)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, delivery, delivery.resp.StatusCode, false, prompt, completion, 0, "", start)
}
