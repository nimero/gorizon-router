package router

import (
	"net/http"

	"gorizon-router/internal/store"
)

type providerKeyPayload struct {
	Name               string `json:"name"`
	APIKey             string `json:"api_key"`
	Weight             int    `json:"weight"`
	StickyProxyID      *int64 `json:"sticky_proxy_id"`
	QuotaRequests      int64  `json:"quota_requests"`
	QuotaTokens        int64  `json:"quota_tokens"`
	QuotaWindowSeconds int64  `json:"quota_window_seconds"`
}

func (p providerKeyPayload) input() store.ProviderKeyInput {
	return store.ProviderKeyInput{
		Name:               p.Name,
		APIKey:             p.APIKey,
		Weight:             p.Weight,
		StickyProxyID:      p.StickyProxyID,
		QuotaRequests:      p.QuotaRequests,
		QuotaTokens:        p.QuotaTokens,
		QuotaWindowSeconds: p.QuotaWindowSeconds,
	}
}

func (s *Server) handleAdminProviderKeyCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	var payload providerKeyPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if payload.APIKey == redactedValue {
		writeError(w, http.StatusBadRequest, "redacted_value", "the redacted placeholder cannot be stored")
		return
	}
	id, err := store.CreateProviderKey(r.Context(), s.writeDB(), providerID, payload.input())
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleAdminProviderKeyUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	keyID, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	var payload providerKeyPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if payload.APIKey == redactedValue {
		writeError(w, http.StatusBadRequest, "redacted_value", "the redacted placeholder cannot be stored")
		return
	}
	updated, err := store.UpdateProviderKey(r.Context(), s.writeDB(), providerID, keyID, payload.input())
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProviderKeyPatch(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	keyID, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	var payload struct {
		Active *bool `json:"active"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if payload.Active == nil {
		writeError(w, http.StatusBadRequest, "missing_active", "active is required")
		return
	}
	updated, err := store.SetProviderKeyActive(r.Context(), s.writeDB(), providerID, keyID, *payload.Active)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_patch_failed", "could not update the provider key")
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProviderKeyQuota(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	keyID, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	var payload struct {
		Requests      int64 `json:"requests"`
		Tokens        int64 `json:"tokens"`
		WindowSeconds int64 `json:"window_seconds"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	updated, err := store.SetProviderKeyQuota(r.Context(), s.writeDB(), providerID, keyID, payload.Requests, payload.Tokens, payload.WindowSeconds)
	if err != nil {
		writeError(w, http.StatusBadRequest, "quota_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProviderKeyDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	keyID, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	deleted, err := store.DeleteProviderKey(r.Context(), s.writeDB(), providerID, keyID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_delete_failed", "could not delete the provider key")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "key_not_found", "provider key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
