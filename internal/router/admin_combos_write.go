package router

import (
	"net/http"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

type comboPayload struct {
	Name     string `json:"name"`
	Strategy string `json:"strategy"`
	Targets  []struct {
		Model      string `json:"model"`
		ProviderID int64  `json:"provider_id"`
		Weight     int    `json:"weight"`
		Timeout    int    `json:"timeout_seconds"`
		Retries    int    `json:"retries"`
	} `json:"targets"`
	Config struct {
		ContextThreshold int64  `json:"context_threshold"`
		LongContextModel string `json:"long_context_model"`
		ImageModel       string `json:"image_model"`
		FirstByteSeconds int    `json:"first_byte_seconds"`
		Retries          int    `json:"retries"`
	} `json:"config"`
}

func (p comboPayload) input() (store.ComboInput, error) {
	strategy, err := domain.ParseComboStrategy(p.Strategy)
	if err != nil {
		return store.ComboInput{}, err
	}
	targets := make([]domain.ComboTarget, 0, len(p.Targets))
	for _, target := range p.Targets {
		targets = append(targets, domain.ComboTarget{
			Model: target.Model, ProviderID: target.ProviderID, Weight: target.Weight,
			TimeoutSeconds: target.Timeout, Retries: target.Retries,
		})
	}
	return store.ComboInput{
		Name:     p.Name,
		Strategy: strategy,
		Targets:  targets,
		Config: domain.ComboConfig{
			ContextThreshold: p.Config.ContextThreshold,
			LongContextModel: p.Config.LongContextModel,
			ImageModel:       p.Config.ImageModel,
			FirstByteSeconds: p.Config.FirstByteSeconds,
			Retries:          p.Config.Retries,
		},
	}, nil
}

func (s *Server) handleAdminComboCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload comboPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_combo", err.Error())
		return
	}
	id, err := store.CreateCombo(r.Context(), s.writeDB(), input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "combo_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleAdminComboUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "comboID")
	if !ok {
		return
	}
	var payload comboPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_combo", err.Error())
		return
	}
	updated, err := store.UpdateCombo(r.Context(), s.writeDB(), id, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "combo_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "combo_not_found", "combo not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminComboDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "comboID")
	if !ok {
		return
	}
	deleted, err := store.DeleteCombo(r.Context(), s.writeDB(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "combo_delete_failed", "could not delete the combo")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "combo_not_found", "combo not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
