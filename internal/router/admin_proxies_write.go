package router

import (
	"errors"
	"net/http"
	"strings"

	"gorizon-router/internal/store"
)

type proxyPoolPayload struct {
	Name             string `json:"name"`
	Strategy         string `json:"strategy"`
	HealthCheckURL   string `json:"health_check_url"`
	CheckIntervalSec int    `json:"check_interval_sec"`
}

func (s *Server) handleAdminProxyPoolCreate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	var payload proxyPoolPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	id, err := store.CreateProxyPool(r.Context(), s.writeDB(), store.ProxyPoolInput{
		Name: payload.Name, Strategy: payload.Strategy,
		HealthCheckURL: payload.HealthCheckURL, CheckIntervalSec: payload.CheckIntervalSec,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "pool_create_failed", err.Error())
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, id) {
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleAdminProxyPoolUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	var payload proxyPoolPayload
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	updated, err := store.UpdateProxyPool(r.Context(), s.writeDB(), poolID, store.ProxyPoolInput{
		Name: payload.Name, Strategy: payload.Strategy,
		HealthCheckURL: payload.HealthCheckURL, CheckIntervalSec: payload.CheckIntervalSec,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, "pool_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "pool_not_found", "proxy pool not found")
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, poolID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProxyPoolDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	deleted, err := store.DeleteProxyPool(r.Context(), s.writeDB(), poolID)
	if err != nil {
		if errors.Is(err, store.ErrPoolInUseByKillSwitch) {
			writeError(w, http.StatusConflict, "pool_in_use_by_kill_switch", err.Error())
			return
		}
		if errors.Is(err, store.ErrPoolInUseByStickyKey) {
			writeError(w, http.StatusConflict, "pool_in_use_by_sticky_key", err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "pool_delete_failed", "could not delete the proxy pool")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "pool_not_found", "proxy pool not found")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, 0) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProxyImport(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	var payload struct {
		Text string `json:"text"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	lines := strings.Split(payload.Text, "\n")
	if len(lines) > 1000 {
		writeError(w, http.StatusBadRequest, "too_many_proxies", "import at most 1000 proxies at once")
		return
	}
	added, invalid, err := store.ImportProxies(r.Context(), s.writeDB(), poolID, lines)
	if err != nil {
		writeError(w, http.StatusBadRequest, "proxy_import_failed", err.Error())
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, poolID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "added": added, "invalid_lines": invalid})
}

func (s *Server) handleAdminProxyUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	proxyID, ok := adminID(w, r, "proxyID")
	if !ok {
		return
	}
	var payload struct {
		URL          string `json:"url"`
		KeepPassword bool   `json:"keep_password"`
	}
	if !decodeAdminJSON(w, r, &payload) {
		return
	}
	updated, err := store.UpdateProxy(r.Context(), s.writeDB(), poolID, proxyID, payload.URL, payload.KeepPassword)
	if err != nil {
		writeError(w, http.StatusBadRequest, "proxy_update_failed", err.Error())
		return
	}
	if !updated {
		writeError(w, http.StatusNotFound, "proxy_not_found", "proxy not found in this pool")
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, poolID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProxyDelete(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	proxyID, ok := adminID(w, r, "proxyID")
	if !ok {
		return
	}
	force := r.URL.Query().Get("force") == "true"
	deleted, err := store.DeleteProxy(r.Context(), s.writeDB(), poolID, proxyID, force)
	if errors.Is(err, store.ErrProxyInUseByStickyKey) {
		writeError(w, http.StatusConflict, "proxy_in_use_by_sticky_key", "proxy is pinned by one or more provider keys; repeat with force=true to unbind them")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "proxy_delete_failed", "could not delete the proxy")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "proxy_not_found", "proxy not found in this pool")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	if !s.reloadProxiesAfterWrite(w, r, poolID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminProxyPing(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	poolID, ok := adminID(w, r, "poolID")
	if !ok {
		return
	}
	if !s.pingProxies(w, r, poolID) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
