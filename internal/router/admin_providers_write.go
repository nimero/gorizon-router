package router

import (
	"encoding/json"
	"errors"
	"net/http"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

type providerPayload struct {
	Name              string          `json:"name"`
	Type              string          `json:"type"`
	BaseURL           string          `json:"base_url"`
	PriceCurrency     string          `json:"price_currency"`
	ProxyPoolID       *int64          `json:"proxy_pool_id"`
	KillSwitch        bool            `json:"kill_switch"`
	KeyRotation       string          `json:"key_rotation"`
	AutoSyncModels    bool            `json:"auto_sync_models"`
	Enabled           bool            `json:"enabled"`
	AuthScheme        string          `json:"auth_scheme"`
	APIProtocol       string          `json:"api_protocol"`
	SupportsResponses *bool           `json:"supports_responses"`
	Compat            json.RawMessage `json:"compat"`
	BalanceProbe      json.RawMessage `json:"balance_probe"`
	Priority          int             `json:"priority"`
}

func (p providerPayload) input() (store.ProviderInput, error) {
	rotation := domain.RotationRoundRobin
	if p.KeyRotation != "" {
		parsed, err := domain.ParseRotationStrategy(p.KeyRotation)
		if err != nil {
			return store.ProviderInput{}, err
		}
		rotation = parsed
	}
	scheme := domain.AuthScheme("")
	if p.AuthScheme != "" {
		parsed, err := domain.ParseAuthScheme(p.AuthScheme)
		if err != nil {
			return store.ProviderInput{}, err
		}
		scheme = parsed
	}
	compat, err := domain.ParseCompat(string(p.Compat))
	if err != nil {
		return store.ProviderInput{}, err
	}
	balanceProbe, err := domain.ParseBalanceProbe(string(p.BalanceProbe))
	if err != nil {
		return store.ProviderInput{}, err
	}
	protocol := domain.DefaultAPIProtocol(p.Type)
	if p.APIProtocol != "" {
		parsed, err := domain.ParseAPIProtocol(p.APIProtocol)
		if err != nil {
			return store.ProviderInput{}, err
		}
		protocol = parsed
	}
	return store.ProviderInput{
		Name:              p.Name,
		Type:              p.Type,
		BaseURL:           p.BaseURL,
		PriceCurrency:     p.PriceCurrency,
		ProxyPoolID:       p.ProxyPoolID,
		KillSwitch:        p.KillSwitch,
		KeyRotation:       rotation,
		AutoSyncModels:    p.AutoSyncModels,
		Enabled:           p.Enabled,
		AuthScheme:        scheme,
		APIProtocol:       protocol,
		SupportsResponses: p.SupportsResponses,
		Compat:            compat,
		BalanceProbe:      balanceProbe,
		Priority:          p.Priority,
	}, nil
}

func (s *Server) handleAdminProviderCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload providerPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_provider", err.Error())
		return
	}
	id, err := store.CreateProvider(r.Context(), s.writeDB(), input)
	if err != nil {
		if errors.Is(err, store.ErrInvalidCurrency) {
			writeError(w, http.StatusBadRequest, "invalid_currency", err.Error())
			return
		}
		if errors.Is(err, store.ErrInvalidBalanceProbe) {
			writeError(w, http.StatusBadRequest, "invalid_balance_probe", err.Error())
			return
		}
		if errors.Is(err, store.ErrKillSwitchRequiresPool) {
			writeError(w, http.StatusBadRequest, "kill_switch_requires_pool", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "provider_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleAdminProviderUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload providerPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_provider", err.Error())
		return
	}
	updated, err := store.UpdateProvider(r.Context(), s.writeDB(), id, input)
	if err != nil {
		if errors.Is(err, store.ErrInvalidCurrency) {
			writeError(w, http.StatusBadRequest, "invalid_currency", err.Error())
			return
		}
		if errors.Is(err, store.ErrInvalidBalanceProbe) {
			writeError(w, http.StatusBadRequest, "invalid_balance_probe", err.Error())
			return
		}
		if errors.Is(err, store.ErrKillSwitchRequiresPool) {
			writeError(w, http.StatusBadRequest, "kill_switch_requires_pool", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "provider_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "provider_not_found", "provider not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type providerPatchPayload struct {
	Enabled     *bool           `json:"enabled"`
	KillSwitch  *bool           `json:"kill_switch"`
	KeyRotation *string         `json:"key_rotation"`
	ProxyPoolID *int64          `json:"proxy_pool_id"`
	Compat      json.RawMessage `json:"compat"`
}

func (s *Server) handleAdminProviderPatch(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload providerPatchPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	patch := store.ProviderPatch{
		Enabled:     payload.Enabled,
		KillSwitch:  payload.KillSwitch,
		ProxyPoolID: payload.ProxyPoolID,
	}
	if payload.KeyRotation != nil {
		rotation, err := domain.ParseRotationStrategy(*payload.KeyRotation)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_rotation", err.Error())
			return
		}
		patch.KeyRotation = &rotation
	}
	if payload.Compat != nil {
		compat, err := domain.ParseCompat(string(payload.Compat))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_compat", err.Error())
			return
		}
		patch.Compat = &compat
	}
	updated, err := store.PatchProvider(r.Context(), s.writeDB(), id, patch)
	if err != nil {
		if errors.Is(err, store.ErrKillSwitchRequiresPool) {
			writeError(w, http.StatusBadRequest, "kill_switch_requires_pool", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "provider_patch_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "provider_not_found", "provider not found or no fields supplied")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminCompatPresets(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": domain.CompatPresets()})
}

func (s *Server) handleAdminProviderDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	deleted, err := store.DeleteProvider(r.Context(), s.writeDB(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "provider_delete_failed", "could not delete the provider")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "provider_not_found", "provider not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
