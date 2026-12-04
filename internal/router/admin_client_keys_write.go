package router

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/store"
)

type clientKeyPayload struct {
	Name          string    `json:"name"`
	AllowedModels *[]string `json:"allowed_models"`
	AllowedIPs    *[]string `json:"allowed_ips"`
	RPMLimit      *int64    `json:"rpm_limit"`
	RPDLimit      *int64    `json:"rpd_limit"`
	TPMLimit      *int64    `json:"tpm_limit"`
	BudgetLimit   *float64  `json:"budget_limit"`
	ResetPeriod   *string   `json:"reset_period"`
	CacheEnabled  *bool     `json:"cache_enabled"`
	Active        *bool     `json:"active"`
	ExpiresAt     *int64    `json:"expires_at"`
}

func (p clientKeyPayload) period() (domain.ResetPeriod, error) {
	if p.ResetPeriod == nil || *p.ResetPeriod == "" {
		return domain.ResetNever, nil
	}
	return domain.ParseResetPeriod(*p.ResetPeriod)
}

func (p clientKeyPayload) input() (store.ClientKeyInput, error) {
	period, err := p.period()
	if err != nil {
		return store.ClientKeyInput{}, err
	}
	var allowedModels, allowedIPs []string
	if p.AllowedModels != nil {
		allowedModels = *p.AllowedModels
	}
	if p.AllowedIPs != nil {
		allowedIPs = *p.AllowedIPs
	}
	var rpm, rpd, tpm int64
	if p.RPMLimit != nil {
		rpm = *p.RPMLimit
	}
	if p.RPDLimit != nil {
		rpd = *p.RPDLimit
	}
	if p.TPMLimit != nil {
		tpm = *p.TPMLimit
	}
	var budget float64
	if p.BudgetLimit != nil {
		budget = *p.BudgetLimit
	}
	cacheEnabled, active := false, false
	if p.CacheEnabled != nil {
		cacheEnabled = *p.CacheEnabled
	}
	if p.Active != nil {
		active = *p.Active
	}
	var expires int64
	if p.ExpiresAt != nil {
		expires = *p.ExpiresAt
	}
	return store.ClientKeyInput{
		ExpiresAt:     expires,
		Name:          p.Name,
		AllowedModels: allowedModels,
		AllowedIPs:    allowedIPs,
		RPMLimit:      rpm,
		RPDLimit:      rpd,
		TPMLimit:      tpm,
		BudgetLimit:   budget,
		ResetPeriod:   period,
		CacheEnabled:  cacheEnabled,
		Active:        active,
	}, nil
}

func (p clientKeyPayload) update() (store.ClientKeyUpdate, error) {
	var period *domain.ResetPeriod
	if p.ResetPeriod != nil {
		parsed, err := p.period()
		if err != nil {
			return store.ClientKeyUpdate{}, err
		}
		period = &parsed
	}
	return store.ClientKeyUpdate{
		ExpiresAt:     p.ExpiresAt,
		Name:          p.Name,
		AllowedModels: p.AllowedModels,
		AllowedIPs:    p.AllowedIPs,
		RPMLimit:      p.RPMLimit,
		RPDLimit:      p.RPDLimit,
		TPMLimit:      p.TPMLimit,
		BudgetLimit:   p.BudgetLimit,
		ResetPeriod:   period,
		CacheEnabled:  p.CacheEnabled,
		Active:        p.Active,
	}, nil
}

type clientKeyActivePayload struct {
	Active *bool `json:"active"`
}

func issueClientKey() (raw, hash, prefix string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("router: generate client key: %w", err)
	}
	raw = "sk-grzn-" + base64.RawURLEncoding.EncodeToString(buf)
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), raw[:12], nil
}

func (s *Server) handleAdminClientKeyCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload clientKeyPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.input()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_client_key", err.Error())
		return
	}
	raw, hash, prefix, err := issueClientKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_issue_failed", "could not generate a client key")
		return
	}
	input.KeyHash = hash
	input.KeyPrefix = prefix
	id, err := store.CreateClientKey(r.Context(), s.writeDB(), input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_create_failed", err.Error())
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "key": raw, "prefix": prefix})
}

func (s *Server) handleAdminClientKeyUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	var payload clientKeyPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	input, err := payload.update()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_client_key", err.Error())
		return
	}
	updated, err := store.UpdateClientKey(r.Context(), s.writeDB(), id, input)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "client_key_not_found", "client key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminClientKeySetActive(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	var payload clientKeyActivePayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	if payload.Active == nil {
		writeError(w, http.StatusBadRequest, "invalid_client_key", "active is required")
		return
	}
	updated, err := store.SetClientKeyActive(r.Context(), s.writeDB(), id, *payload.Active)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_update_failed", "could not update the client key")
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "client_key_not_found", "client key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminClientKeyReissue(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	raw, hash, prefix, err := issueClientKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_issue_failed", "could not generate a client key")
		return
	}
	updated, err := store.ReissueClientKey(r.Context(), s.writeDB(), id, hash, prefix)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_reissue_failed", "could not reissue the client key")
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "client_key_not_found", "client key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "key": raw, "prefix": prefix})
}

func (s *Server) handleAdminClientKeyDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	id, ok := adminID(w, r, "keyID")
	if !ok {
		return
	}
	deleted, err := store.DeleteClientKey(r.Context(), s.writeDB(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "key_delete_failed", "could not delete the client key")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "client_key_not_found", "client key not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
