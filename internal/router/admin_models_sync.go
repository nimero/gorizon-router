package router

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/store"
)

func (s *Server) handleAdminModelSync(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	provider, ok := s.cache.Provider(providerID)
	if !ok {
		writeError(w, http.StatusNotFound, "provider_not_loaded", "provider is disabled or not loaded")
		return
	}
	keys := s.cache.ProviderKeys(providerID)
	if len(keys) == 0 {
		writeError(w, http.StatusBadRequest, "provider_has_no_keys", "add a provider key before syncing models")
		return
	}
	key := keys[0]
	for _, candidate := range keys {
		if candidate.Status == domain.KeyActive {
			key = candidate
			break
		}
	}

	ids, err := s.fetchUpstreamModels(r.Context(), provider, key)
	if err != nil {
		writeError(w, http.StatusBadGateway, "model_sync_failed", err.Error())
		return
	}
	added, err := store.UpsertSyncedModels(r.Context(), s.db, providerID, ids)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_sync_failed", "could not save synced models")
		return
	}
	if !s.reloadAfterWrite(w, r) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "total": len(ids), "models": ids})
}

func (s *Server) fetchUpstreamModels(ctx context.Context, provider domain.Provider, key domain.ProviderKey) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	url := strings.TrimRight(provider.BaseURL, "/") + "/v1/models"
	switch provider.Type {
	case "ollama":
		url = strings.TrimRight(provider.BaseURL, "/") + "/api/tags"
	case "gemini":
		url = strings.TrimRight(provider.BaseURL, "/") + "/v1beta/models"
	}
	req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, routeFor(provider, key)), http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("model sync: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	setProviderAuth(req.Header, provider, key.APIKey.Reveal())
	if provider.Type == "anthropic" && req.Header.Get("anthropic-version") == "" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}

	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("model sync: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
		return nil, fmt.Errorf("model sync: %s returned %s: %s", url, resp.Status, strings.TrimSpace(string(body)))
	}

	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("model sync: decode: %w", err)
	}
	var ids []string
	for _, model := range payload.Data {
		if id := strings.TrimSpace(model.ID); id != "" {
			ids = append(ids, id)
		}
	}
	for _, model := range payload.Models {
		name := strings.TrimSpace(strings.TrimPrefix(model.Name, "models/"))
		if name != "" {
			ids = append(ids, name)
		}
	}
	return ids, nil
}
