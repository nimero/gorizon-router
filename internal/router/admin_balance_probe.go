package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/quota"
)

func (s *Server) handleAdminBalanceProbePresets(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": domain.BalanceProbePresets()})
}

func (s *Server) handleAdminBalanceProbeTest(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload map[string]json.RawMessage
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	var keyID int64
	if raw, ok := payload["key_id"]; ok {
		if err := json.Unmarshal(raw, &keyID); err != nil || keyID <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_key", "key_id must be a positive integer")
			return
		}
	}
	configRaw, ok := payload["config"]
	if !ok {
		delete(payload, "key_id")
		configRaw, _ = json.Marshal(payload)
	}
	probe, err := domain.ParseBalanceProbe(string(configRaw))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_balance_probe", err.Error())
		return
	}
	provider, ok := s.cache.Provider(providerID)
	if !ok {
		writeError(w, http.StatusNotFound, "provider_not_loaded", "provider is disabled or not loaded")
		return
	}
	if err := probe.Validate(provider.BaseURL); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_balance_probe", err.Error())
		return
	}
	var key domain.ProviderKey
	for _, candidate := range s.cache.ProviderKeys(providerID) {
		if candidate.ID == keyID {
			key = candidate
			break
		}
	}
	if key.ID == 0 {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	provider.BalanceProbe = probe
	ctx, cancel := context.WithTimeout(r.Context(), s.probeTimeout)
	defer cancel()
	observation, err := quota.ProbeBalance(ctx, s.client, provider, key)
	if err != nil {
		var probeErr *quota.ProbeError
		if errors.As(err, &probeErr) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": map[string]any{
				"code": probeErr.Code, "message": probeErr.Error(), "keys": probeErr.Keys,
			}})
			return
		}
		if errors.Is(err, context.DeadlineExceeded) {
			writeError(w, http.StatusGatewayTimeout, "balance_probe_timeout", "the balance probe did not answer in time")
			return
		}
		writeError(w, http.StatusBadGateway, "balance_probe_failed", "balance probe failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"balance": observation.Balance, "currency": observation.Currency,
	})
}
