package router

import (
	"net/http"
	"time"

	"gorizon-router/internal/quota"
	"gorizon-router/internal/store"
)

type adminQuota struct {
	ProviderID   int64  `json:"provider_id"`
	ProviderName string `json:"provider_name"`
	ProviderType string `json:"provider_type"`
	KeyID        int64  `json:"key_id"`
	KeyName      string `json:"key_name"`
	KeyStatus    string `json:"key_status"`

	RuleRequests     int64 `json:"rule_requests"`
	RuleTokens       int64 `json:"rule_tokens"`
	WindowSeconds    int64 `json:"window_seconds"`
	RequestsInWindow int64 `json:"requests_in_window"`
	TokensInWindow   int64 `json:"tokens_in_window"`

	WindowResetsAt    *time.Time `json:"window_resets_at,omitempty"`
	RemainingRequests *int64     `json:"remaining_requests,omitempty"`
	RemainingTokens   *int64     `json:"remaining_tokens,omitempty"`
	LimitRequests     *int64     `json:"limit_requests,omitempty"`
	LimitTokens       *int64     `json:"limit_tokens,omitempty"`
	ResetsAt          *time.Time `json:"resets_at,omitempty"`
	Balance           *float64   `json:"balance,omitempty"`
	Currency          string     `json:"currency,omitempty"`
	BalanceBase       *float64   `json:"balance_base,omitempty"`
	BaseCurrency      string     `json:"base_currency,omitempty"`
	ObservedAt        *time.Time `json:"observed_at,omitempty"`
}

func (s *Server) handleAdminQuotas(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providers, err := store.ListProviders(r.Context(), s.db)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "quotas_unavailable", "could not read provider keys")
		return
	}
	s.applyKeyRuntime(providers)
	writeJSON(w, http.StatusOK, map[string]any{"data": s.quotaViews(providers)})
}

func (s *Server) quotaViews(providers []store.ProviderAdmin) []adminQuota {
	var views []adminQuota
	for _, provider := range providers {
		for _, key := range provider.Keys {
			view := adminQuota{
				ProviderID:   provider.ID,
				ProviderName: provider.Name,
				ProviderType: provider.Type,
				KeyID:        key.ID,
				KeyName:      key.Name,
				KeyStatus:    key.Status,
			}
			if s.quotas != nil {
				if snapshot, ok := s.quotas.Snapshot(key.ID); ok {
					applyQuotaSnapshot(&view, snapshot)
				}
			}
			s.convertQuotaBalance(&view)
			views = append(views, view)
		}
	}
	return views
}

func applyQuotaSnapshot(view *adminQuota, snapshot quota.Snapshot) {
	rule := snapshot.Rule
	if rule.Valid() {
		view.RuleRequests = rule.Requests
		view.RuleTokens = rule.Tokens
		view.WindowSeconds = int64(rule.Window.Seconds())
	}
	view.RequestsInWindow = snapshot.RequestsInWindow
	view.TokensInWindow = snapshot.TokensInWindow
	if !snapshot.WindowResetsAt.IsZero() {
		at := snapshot.WindowResetsAt
		view.WindowResetsAt = &at
	}

	obs := snapshot.Upstream
	view.RemainingRequests = obs.RemainingRequests
	view.RemainingTokens = obs.RemainingTokens
	view.LimitRequests = obs.LimitRequests
	view.LimitTokens = obs.LimitTokens
	view.Balance = obs.Balance
	view.Currency = obs.Currency
	if !obs.ResetsAt.IsZero() {
		at := obs.ResetsAt
		view.ResetsAt = &at
	}
	if !obs.At.IsZero() {
		at := obs.At
		view.ObservedAt = &at
	}
}

func (s *Server) convertQuotaBalance(view *adminQuota) {
	if view.Balance == nil || view.Currency == "" {
		return
	}
	s.moneyMu.RLock()
	money := s.money
	s.moneyMu.RUnlock()
	if money == nil {
		return
	}
	view.BaseCurrency = money.Base()
	if view.Currency == money.Base() {
		return
	}
	if _, ok := money.Rate(view.Currency); !ok {
		return
	}
	base := money.Convert(*view.Balance, view.Currency)
	view.BalanceBase = &base
}
