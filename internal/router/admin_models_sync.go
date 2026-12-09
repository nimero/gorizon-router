package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/store"
)

func (s *Server) handleAdminModelSync(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	provider, ok := s.cache.Provider(providerID)
	if !ok {
		writeError(w, http.StatusNotFound, "provider_not_loaded", "provider is disabled or not loaded")
		return
	}
	keys := s.cache.ProviderKeys(providerID)
	if len(keys) == 0 {
		writeError(w, http.StatusBadRequest, "provider_has_no_keys", "add a provider key before syncing models")
		return
	}
	key := keys[0]
	for _, candidate := range keys {
		if candidate.Status == domain.KeyActive {
			key = candidate
			break
		}
	}

	models, err := s.fetchUpstreamModels(r.Context(), provider, key)
	if err != nil {
		writeError(w, http.StatusBadGateway, "model_sync_failed", err.Error())
		return
	}
	ids := make([]string, 0, len(models))
	for _, model := range models {
		ids = append(ids, model.ModelID)
	}
	full := r.URL.Query().Get("full") == "1" || r.URL.Query().Get("full") == "true"
	result, err := store.SyncModels(r.Context(), s.writeDB(), providerID, models, full)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_sync_failed", "could not save synced models")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"added": result.Added, "updated": result.Updated,
		"total": len(models), "full": full, "models": ids, "missing": result.Missing,
	})
}

func (s *Server) handleAdminModelsDeleteAll(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	scope := r.URL.Query().Get("scope")
	if scope != "all" && scope != "missing" {
		writeError(w, http.StatusBadRequest, "invalid_scope", "scope must be all or missing")
		return
	}
	deleted, err := store.DeleteProviderModels(r.Context(), s.writeDB(), providerID, scope == "missing")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_delete_failed", "could not delete the models")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": deleted})
}

func (s *Server) handleAdminModelCurrencyReset(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload struct {
		Scope string `json:"scope"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if payload.Scope != "all" && payload.Scope != "sync" {
		writeError(w, http.StatusBadRequest, "invalid_scope", "scope must be all or sync")
		return
	}
	updated, err := store.ResetProviderModelsCurrency(r.Context(), s.writeDB(), providerID, payload.Scope)
	if errors.Is(err, store.ErrProviderNotFound) {
		writeError(w, http.StatusNotFound, "provider_not_found", "provider not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "currency_reset_failed", "could not reset model currency")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"updated": updated})
}

func (s *Server) fetchUpstreamModels(ctx context.Context, provider domain.Provider, key domain.ProviderKey) ([]store.SyncedModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	path := "/v1/models"
	switch provider.Type {
	case "ollama":
		path = "/api/tags"
	case "gemini":
		path = "/v1beta/models"
	}
	url := endpoint.Join(provider.BaseURL, provider.Compat.UpstreamPath(path))
	req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, routeFor(provider, key)), http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("model sync: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	applyProviderHeaders(req.Header, provider.Compat)
	setProviderAuth(req.Header, provider, key.APIKey.Reveal())
	if provider.Type == "anthropic" && req.Header.Get("anthropic-version") == "" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("model sync: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
		return nil, &modelListError{url: url, status: resp.Status, body: strings.TrimSpace(string(body))}
	}

	var payload struct {
		Data []struct {
			ID               string          `json:"id"`
			Type             string          `json:"type"`
			Modalities       json.RawMessage `json:"modalities"`
			InputModalities  []string        `json:"input_modalities"`
			OutputModalities []string        `json:"output_modalities"`
			ContextWindow    int             `json:"context_window"`
			ContextLength    int             `json:"context_length"`
			InputPricePer1M  float64         `json:"input_price_per_1m"`
			OutputPricePer1M float64         `json:"output_price_per_1m"`
			PricingBasis     string          `json:"pricing_basis"`
			Pricing          struct {
				Prompt     json.RawMessage `json:"prompt"`
				Completion json.RawMessage `json:"completion"`
			} `json:"pricing"`
			Cost struct {
				Text struct {
					Input struct {
						Price float64 `json:"price"`
					} `json:"input"`
					Output struct {
						Price float64 `json:"price"`
					} `json:"output"`
				} `json:"text"`
			} `json:"cost"`
			Limit struct {
				Context int `json:"context"`
			} `json:"limit"`
			Architecture struct {
				InputModalities  []string `json:"input_modalities"`
				OutputModalities []string `json:"output_modalities"`
			} `json:"architecture"`
		} `json:"data"`
		Models []struct {
			Name                       string   `json:"name"`
			SupportedGenerationMethods []string `json:"supportedGenerationMethods"`
			InputModalities            []string `json:"inputModalities"`
			OutputModalities           []string `json:"outputModalities"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("model sync: decode: %w", err)
	}
	var models []store.SyncedModel
	for _, entry := range payload.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			continue
		}
		inputs := entry.InputModalities
		outputs := entry.OutputModalities
		if len(entry.Architecture.InputModalities) > 0 {
			inputs = entry.Architecture.InputModalities
		}
		if len(entry.Architecture.OutputModalities) > 0 {
			outputs = entry.Architecture.OutputModalities
		}
		set := map[domain.Modality]bool{}
		if entry.Type != "" {
			addExplicitModality(set, entry.Type)
		}
		if len(entry.Modalities) > 0 {
			flat, in, out := decodeModalitiesField(entry.Modalities)
			for _, raw := range flat {
				addExplicitModality(set, raw)
			}
			if len(inputs) == 0 {
				inputs = in
			}
			if len(outputs) == 0 {
				outputs = out
			}
		}
		addIOModalities(set, inputs, outputs)
		explicit := len(set) > 0
		inputPrice, outputPrice := entry.InputPricePer1M, entry.OutputPricePer1M
		if entry.PricingBasis != "" && !strings.EqualFold(strings.TrimSpace(entry.PricingBasis), "tokens") {
			inputPrice, outputPrice = 0, 0
		} else {
			if inputPrice == 0 {
				inputPrice = entry.Cost.Text.Input.Price
			}
			if outputPrice == 0 {
				outputPrice = entry.Cost.Text.Output.Price
			}
			if inputPrice == 0 {
				inputPrice = parseRawPrice(entry.Pricing.Prompt) * 1_000_000
			}
			if outputPrice == 0 {
				outputPrice = parseRawPrice(entry.Pricing.Completion) * 1_000_000
			}
		}
		contextLength := entry.ContextWindow
		if contextLength == 0 {
			contextLength = entry.ContextLength
		}
		if contextLength == 0 {
			contextLength = entry.Limit.Context
		}
		models = append(models, store.SyncedModel{
			ModelID: id, Modalities: canonicalModalities(set), ModalitiesExplicit: explicit,
			Input: normalizeModalityNames(inputs), Output: normalizeModalityNames(outputs),
			InputPrice: inputPrice, OutputPrice: outputPrice,
			ContextLength: contextLength,
		})
	}
	for _, entry := range payload.Models {
		name := strings.TrimSpace(strings.TrimPrefix(entry.Name, "models/"))
		if name == "" {
			continue
		}
		set := map[domain.Modality]bool{}
		for _, method := range entry.SupportedGenerationMethods {
			switch strings.ToLower(method) {
			case "generatecontent", "streamgeneratecontent":
				set[domain.ModalityChat] = true
			case "embedcontent", "batchembedcontent", "batchembedcontents":
				set[domain.ModalityEmbedding] = true
			case "predict":
				set[domain.ModalityImage] = true
			case "predictlongrunning":
				set[domain.ModalityVideo] = true
			}
		}
		addIOModalities(set, entry.InputModalities, entry.OutputModalities)
		models = append(models, store.SyncedModel{
			ModelID: name, Modalities: canonicalModalities(set), ModalitiesExplicit: len(set) > 0,
			Input: normalizeModalityNames(entry.InputModalities), Output: normalizeModalityNames(entry.OutputModalities),
		})
	}
	return models, nil
}

// modelListError is a non-200 answer to the model list request.
type modelListError struct{ url, status, body string }

func (e *modelListError) Error() string {
	return fmt.Sprintf("model sync: %s returned %s: %s", e.url, e.status, e.body)
}

func decodeModalitiesField(raw json.RawMessage) (flat, inputs, outputs []string) {
	if err := json.Unmarshal(raw, &flat); err == nil {
		return flat, nil, nil
	}
	var object struct {
		Input            []string `json:"input"`
		Output           []string `json:"output"`
		InputModalities  []string `json:"input_modalities"`
		OutputModalities []string `json:"output_modalities"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, nil, nil
	}
	inputs = append(object.Input, object.InputModalities...)
	outputs = append(object.Output, object.OutputModalities...)
	return nil, inputs, outputs
}

func addExplicitModality(set map[domain.Modality]bool, raw string) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "chat", "text", "text-generation", "completion", "completions", "generatecontent", "streamgeneratecontent":
		set[domain.ModalityChat] = true
	case "embedding", "embeddings", "embedcontent", "batchembedcontent", "batchembedcontents":
		set[domain.ModalityEmbedding] = true
	case "tts", "text-to-speech", "speech", "audio-generation":
		set[domain.ModalityTTS] = true
	case "stt", "transcription", "audio-transcription":
		set[domain.ModalitySTT] = true
	case "image", "images", "image-generation":
		set[domain.ModalityImage] = true
	case "video", "videos", "video-generation":
		set[domain.ModalityVideo] = true
	case "rerank", "reranking":
		set[domain.ModalityRerank] = true
	}
}

func addIOModalities(set map[domain.Modality]bool, inputs, outputs []string) {
	hasTextIn, hasTextOut := containsString(inputs, "text"), containsString(outputs, "text")
	for _, raw := range outputs {
		switch value := strings.ToLower(strings.TrimSpace(raw)); {
		case value == "embedding" || value == "embeddings":
			set[domain.ModalityEmbedding] = true
		case value == "audio" || value == "speech" || strings.HasPrefix(value, "audio/"):
			set[domain.ModalityTTS] = true
		case value == "image" || value == "images" || strings.HasPrefix(value, "image/"):
			set[domain.ModalityImage] = true
		case value == "video" || value == "videos" || strings.HasPrefix(value, "video/"):
			set[domain.ModalityVideo] = true
		}
	}
	for _, raw := range inputs {
		switch value := strings.ToLower(strings.TrimSpace(raw)); {
		case value == "audio" || value == "speech" || strings.HasPrefix(value, "audio/"):
			set[domain.ModalitySTT] = true
		case value == "image" || value == "images" || strings.HasPrefix(value, "image/"):
			set[domain.ModalityImage] = true
		case value == "video" || value == "videos" || strings.HasPrefix(value, "video/"):
			set[domain.ModalityVideo] = true
		}
	}
	if hasTextIn && hasTextOut {
		set[domain.ModalityChat] = true
	}
}

// normalizeModalityNames lowercases and deduplicates the upstream's names for
// display, keeping their order.
func normalizeModalityNames(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, name := range raw {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	return out
}

func parseRawPrice(raw json.RawMessage) float64 {
	if len(raw) == 0 {
		return 0
	}
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" {
		return 0
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return value
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(strings.TrimSpace(value), want) {
			return true
		}
	}
	return false
}

func canonicalModalities(set map[domain.Modality]bool) []domain.Modality {
	mods := make([]domain.Modality, 0, len(set))
	for modality := range set {
		mods = append(mods, modality)
	}
	normalized, err := domain.NormalizeModalities(mods)
	if err != nil || len(normalized) == 0 {
		return []domain.Modality{domain.ModalityChat}
	}
	return normalized
}
