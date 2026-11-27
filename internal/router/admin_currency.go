package router

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorizon-router/internal/currency"
	"gorizon-router/internal/store"
)

func (s *Server) handleAdminCurrencySync(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	if s.currencySync == nil {
		writeError(w, http.StatusServiceUnavailable, "currency_sync_disabled", "currency sync is not configured")
		return
	}
	if err := s.currencySync.SyncOnce(r.Context()); err != nil {
		if errors.Is(err, currency.ErrNotConfigured) {
			writeError(w, http.StatusBadRequest, "currency_sync_not_configured", "currency sync source is not configured")
			return
		}
		slog.Warn("admin: currency sync failed", "error", err)
		writeError(w, http.StatusBadGateway, "currency_sync_failed", "currency sync failed: "+syncDetailForClient(err))
		return
	}
	syncedAt, _ := s.currencySyncTime(r)
	rates := 0
	s.moneyMu.RLock()
	if s.money != nil {
		rates = len(s.money.Rates())
	}
	s.moneyMu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"rates": rates, "synced_at": syncedAt,
	})
}

func (s *Server) currencySyncTime(r *http.Request) (time.Time, bool) {
	if s.db == nil {
		return time.Time{}, false
	}
	raw, err := store.GetSetting(r.Context(), s.db, "currency_sync_at")
	if err != nil || raw == "" {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || seconds <= 0 {
		return time.Time{}, false
	}
	return time.Unix(seconds, 0).UTC(), true
}

// syncDetailForClient turns a sync error into one line the operator can act on.
// Sync errors are built from the endpoint host and the status, never from the
// full URL, so the detail cannot carry a credential from the query string.
func syncDetailForClient(err error) string {
	detail := strings.TrimSpace(strings.TrimPrefix(err.Error(), "currency: "))
	if detail == "" {
		return "unknown error"
	}
	return detail
}
