package router

import (
	"errors"
	"net/http"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

type modelPayload struct {
	ModelID       string                `json:"model_id"`
	Alias         string                `json:"alias"`
	Modality      string                `json:"modality"`
	Modalities    []string              `json:"modalities"`
	InputPrice    float64               `json:"input_price"`
	OutputPrice   float64               `json:"output_price"`
	Currency      string                `json:"currency"`
	ContextLength int                   `json:"context_length"`
	Enabled       bool                  `json:"enabled"`
	Upstream      domain.UpstreamConfig `json:"upstream"`
}

func (p modelPayload) input() (store.ModelInput, error) {
	modalities := make([]domain.Modality, 0, len(p.Modalities))
	for _, raw := range p.Modalities {
		modality, err := domain.ParseModality(raw)
		if err != nil {
			return store.ModelInput{}, err
		}
		modalities = append(modalities, modality)
	}
	primary := domain.ModalityChat
	if p.Modality != "" {
		parsed, err := domain.ParseModality(p.Modality)
		if err != nil {
			return store.ModelInput{}, err
		}
		primary = parsed
	}
	if len(modalities) == 0 && p.Modality == "" {
		modalities = []domain.Modality{primary}
	}
	if err := p.Upstream.Validate(); err != nil {
		return store.ModelInput{}, err
	}
	return store.ModelInput{
		ModelID:       p.ModelID,
		Alias:         p.Alias,
		Modality:      primary,
		Modalities:    modalities,
		InputPrice:    p.InputPrice,
		OutputPrice:   p.OutputPrice,
		Currency:      p.Currency,
		ContextLength: p.ContextLength,
		Enabled:       p.Enabled,
		Upstream:      p.Upstream,
	}, nil
}

func (s *Server) handleAdminModelCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload modelPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_model", err.Error())
		return
	}
	id, err := store.CreateModel(r.Context(), s.writeDB(), providerID, input)
	if err != nil {
		if errors.Is(err, store.ErrInvalidCurrency) {
			writeError(w, http.StatusBadRequest, "invalid_currency", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "model_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleAdminModelUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	modelID, ok := adminID(w, r, "modelID")
	if !ok {
		return
	}
	var payload modelPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_model", err.Error())
		return
	}
	updated, err := store.UpdateModel(r.Context(), s.writeDB(), providerID, modelID, input)
	if err != nil {
		if errors.Is(err, store.ErrInvalidCurrency) {
			writeError(w, http.StatusBadRequest, "invalid_currency", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "model_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "model_not_found", "model not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminModelDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	modelID, ok := adminID(w, r, "modelID")
	if !ok {
		return
	}
	deleted, err := store.DeleteModel(r.Context(), s.writeDB(), providerID, modelID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_delete_failed", "could not delete the model")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "model_not_found", "model not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
