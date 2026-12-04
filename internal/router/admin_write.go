package router

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"gorizon-router/internal/proxy"
	"gorizon-router/internal/store"
)

func decodeAdminJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "request body must be valid JSON")
		return false
	}
	return true
}

func adminID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid_id", name+" must be a positive integer")
		return 0, false
	}
	return id, true
}

// reloadAfterWrite republishes the hot snapshot. A write that cannot be
// reloaded is reported instead of silently leaving the old routing live.
func (s *Server) reloadAfterWrite(w http.ResponseWriter, r *http.Request) bool {
	if err := s.reload(r.Context()); err != nil {
		slog.Error("admin: reload after write failed", "error", err)
		writeError(w, http.StatusInternalServerError, "reload_failed", "saved, but the routing snapshot could not reload")
		return false
	}
	return true
}

// reloadProxies rebuilds the proxy topology. Writes can check in the
// background; the explicit PING action waits for the result.
func (s *Server) reloadProxies(ctx context.Context, poolID int64, check bool) error {
	if s.db == nil || s.proxies == nil {
		return nil
	}
	configs, err := store.LoadProxyState(ctx, s.db)
	if err != nil {
		return err
	}
	s.proxies.Replace(configs)
	checker := proxy.NewHealthChecker(s.proxies, proxy.DefaultHealthTimeout)
	if check {
		if poolID > 0 {
			checker.CheckPool(ctx, poolID)
		} else {
			checker.Check(ctx)
		}
		return nil
	}
	go func() {
		if poolID > 0 {
			checker.CheckPool(context.Background(), poolID)
		} else {
			checker.Check(context.Background())
		}
	}()
	return nil
}

func (s *Server) reloadProxiesAfterWrite(w http.ResponseWriter, r *http.Request, poolID int64) bool {
	if err := s.reloadProxies(r.Context(), poolID, false); err != nil {
		slog.Error("admin: proxy reload failed", "error", err)
		writeError(w, http.StatusInternalServerError, "proxy_reload_failed", "saved, but the proxy topology could not reload")
		return false
	}
	return true
}

func (s *Server) pingProxies(w http.ResponseWriter, r *http.Request, poolID int64) bool {
	if err := s.reloadProxies(r.Context(), poolID, true); err != nil {
		slog.Error("admin: proxy ping failed", "error", err)
		writeError(w, http.StatusInternalServerError, "proxy_ping_failed", "could not check the proxy pool")
		return false
	}
	return true
}
