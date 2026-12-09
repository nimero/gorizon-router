package router

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"gorizon-router/internal/domain"
)

const (
	modelCheckTimeout = 25 * time.Second
	modelCheckDetail  = 600
)

// handleAdminModelCheck sends one short chat request through the same pipeline a
// client uses: proxy, translation, compatibility profile and key rotation.
func (s *Server) handleAdminModelCheck(w http.ResponseWriter, r *http.Request) {
	if !s.adminDB(w, r) {
		return
	}
	providerID, ok := adminID(w, r, "providerID")
	if !ok {
		return
	}
	modelID, ok := adminID(w, r, "modelID")
	if !ok {
		return
	}
	model, ok := s.loadedModel(r.Context(), providerID, modelID)
	if !ok {
		writeError(w, http.StatusNotFound, "model_not_loaded", "enable the model and its provider first")
		return
	}
	if len(model.Modalities) > 0 && !slices.Contains(model.Modalities, domain.ModalityChat) {
		writeError(w, http.StatusBadRequest, "model_not_chat", "only chat models can be checked")
		return
	}
	body, err := json.Marshal(map[string]any{
		"model":    model.PublicID(),
		"messages": []map[string]string{{"role": "user", "content": "Reply with the word OK."}},
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_check_failed", "could not build the request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), modelCheckTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, chatCompletionsPath, bytes.NewReader(body))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "model_check_failed", "could not build the request")
		return
	}
	request.Header.Set("Content-Type", "application/json")
	shape := requestShape{
		Model: model.PublicID(), Raw: body, Size: int64(len(body)),
		ClientPath: chatCompletionsPath, ClientProtocol: domain.ProtocolOpenAI,
	}

	start := time.Now()
	delivery, _, _, err := s.dispatch(request, bytes.NewReader(body), shape, []domain.Model{model})
	if err != nil {
		writeModelCheck(w, false, statusForError(err), start, "", err.Error())
		return
	}
	defer delivery.cancel()
	defer func() { delivery.resp.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(delivery.resp.Body, 64<<10))
	if err != nil {
		writeModelCheck(w, false, http.StatusBadGateway, start, delivery.key.Name, "could not read the answer")
		return
	}
	passed := delivery.resp.StatusCode >= http.StatusOK && delivery.resp.StatusCode < http.StatusMultipleChoices
	detail := ""
	if !passed {
		detail = string(answer)
	}
	writeModelCheck(w, passed, delivery.resp.StatusCode, start, delivery.key.Name, detail)
}

// loadedModel finds an enabled model of an enabled provider in the live snapshot.
func (s *Server) loadedModel(ctx context.Context, providerID, modelID int64) (domain.Model, bool) {
	var public string
	err := s.db.QueryRowContext(ctx,
		`SELECT COALESCE(NULLIF(alias, ''), model_id) FROM models WHERE id = ? AND provider_id = ?`,
		modelID, providerID).Scan(&public)
	if err != nil {
		return domain.Model{}, false
	}
	for _, model := range s.cache.FindModels(public) {
		if model.ID == modelID {
			_, ok := s.cache.Provider(model.ProviderID)
			return model, ok
		}
	}
	return domain.Model{}, false
}

func writeModelCheck(w http.ResponseWriter, ok bool, status int, start time.Time, key, detail string) {
	detail = strings.TrimSpace(detail)
	if len(detail) > modelCheckDetail {
		detail = strings.ToValidUTF8(detail[:modelCheckDetail], "")
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": ok, "status": status, "duration_ms": time.Since(start).Milliseconds(), "key": key, "detail": detail,
	})
}
