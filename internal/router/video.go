package router

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"gorizon-router/internal/clientip"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/requestid"
	"gorizon-router/internal/videotask"
)

// handleVideoCreate forwards an async generation request and remembers which
// provider and key own the returned task.
func (s *Server) handleVideoCreate(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	body, shape, cleanup, err := readBody(r, s.bodyLimiter)
	defer cleanup()
	if err != nil {
		if errors.Is(err, errServerBusy) {
			w.Header().Set("Retry-After", "1")
			s.logRejection(key, r, "", "video", false, http.StatusServiceUnavailable, err.Error(), start)
			writeError(w, http.StatusServiceUnavailable, "server_busy", "the server is buffering too many request bodies")
			return
		}
		s.logRejection(key, r, "", "video", false, http.StatusBadRequest, err.Error(), start)
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if shape.Model == "" {
		s.logRejection(key, r, "", "video", shape.Stream, http.StatusBadRequest, "model is required", start)
		writeError(w, http.StatusBadRequest, "invalid_request", "model is required")
		return
	}
	if !key.AllowsModel(shape.Model) {
		s.logRejection(key, r, shape.Model, "video", shape.Stream, http.StatusForbidden, "this key may not call "+shape.Model, start)
		writeError(w, http.StatusForbidden, "model_not_allowed", "this key may not call "+shape.Model)
		return
	}

	attempts := s.attemptsFor(shape.Model, shape.Raw)
	if len(attempts) == 0 {
		s.logRejection(key, r, shape.Model, "video", shape.Stream, http.StatusNotFound, "model "+shape.Model+" not found", start)
		writeError(w, http.StatusNotFound, "model_not_found", "model "+shape.Model+" not found")
		return
	}

	delivery, _, err := s.dispatch(r, body, shape, attempts)
	if err != nil {
		status := statusForError(err)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, "video", shape.Stream, nil, status, false, 0, 0, 0, err.Error(), start)
		s.writeDispatchError(w, err, status)
		return
	}
	defer delivery.cancel()
	defer delivery.resp.Body.Close()

	responseBody, fits, err := readBounded(delivery.resp.Body)
	if err != nil {
		s.logRejection(key, r, shape.Model, "video", shape.Stream, http.StatusBadGateway, "could not read the upstream response", start)
		writeError(w, http.StatusBadGateway, "upstream_read_failed", "could not read the upstream response")
		return
	}
	if fits && delivery.resp.StatusCode >= 200 && delivery.resp.StatusCode < 300 && s.video != nil {
		if taskID := videotask.ExtractID(responseBody); taskID != "" {
			task := videotask.Task{
				ID:             taskID,
				ClientKeyID:    key.ID,
				ProviderID:     delivery.provider.ID,
				ProviderKeyID:  delivery.key.ID,
				UpstreamTaskID: taskID,
				CreatedAt:      start,
			}
			if err := s.video.Save(r.Context(), task); err != nil {
				slog.Error("router: save video task mapping", "task", taskID, "error", err)
			}
		}
	}

	copyResponseHeaders(w.Header(), delivery.resp.Header)
	w.WriteHeader(delivery.resp.StatusCode)
	_, _ = w.Write(responseBody)
	if !fits {
		_, _ = io.Copy(w, delivery.resp.Body)
	}
	s.quotas.Record(delivery.key.ID, 0)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, "video", shape.Stream, delivery, delivery.resp.StatusCode, false, 0, 0, 0, "", start)
}

// videoStatusPath swaps the public task id for the upstream one. Only the last
// segment carries the task: a first-match replacement rewrites the prefix when
// a short id such as "vid" also appears inside "/v1/video/".
func videoStatusPath(path, taskID, upstreamID string) string {
	index := strings.LastIndexByte(path, '/')
	if index < 0 || path[index+1:] != taskID {
		return path
	}
	return path[:index+1] + url.PathEscape(upstreamID)
}

// handleVideoStatus polls the provider that owns the task, with the exact key
// that created it. Ownership is checked before any upstream call.
func (s *Server) handleVideoStatus(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	taskID := chi.URLParam(r, "taskID")

	if s.video == nil {
		s.logRejection(key, r, "video-task", "video", false, http.StatusNotFound, "video task not found", start)
		writeError(w, http.StatusNotFound, "task_not_found", "video task not found")
		return
	}
	task, ok, err := s.video.Get(r.Context(), taskID)
	if err != nil {
		s.logRejection(key, r, "video-task", "video", false, http.StatusBadGateway, "could not read the video task", start)
		writeError(w, http.StatusBadGateway, "task_lookup_failed", "could not read the video task")
		return
	}
	if !ok || task.ClientKeyID != key.ID {
		s.logRejection(key, r, "video-task", "video", false, http.StatusNotFound, "video task not found", start)
		writeError(w, http.StatusNotFound, "task_not_found", "video task not found")
		return
	}

	provider, ok := s.cache.Provider(task.ProviderID)
	if !ok {
		s.logRejection(key, r, "video-task", "video", false, http.StatusNotFound, "provider of the video task is gone", start)
		writeError(w, http.StatusNotFound, "task_not_found", "provider of the video task is gone")
		return
	}
	upstreamKey, ok := s.keys.Key(task.ProviderID, task.ProviderKeyID)
	if !ok {
		s.logRejection(key, r, "video-task", "video", false, http.StatusServiceUnavailable, "the key that owns the task is gone", start)
		writeError(w, http.StatusServiceUnavailable, "upstream_key_unavailable", "the key that owns the task is gone")
		return
	}

	path := videoStatusPath(r.URL.Path, taskID, task.UpstreamTaskID)
	target := endpoint.Join(provider.BaseURL, provider.Compat.UpstreamPath(path))
	ctx, cancel := context.WithTimeout(r.Context(), s.upstream)
	defer cancel()
	req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, routeFor(provider, upstreamKey)), http.MethodGet, target, bytes.NewReader(nil))
	if err != nil {
		s.logRejection(key, r, "video-task", "video", false, http.StatusBadGateway, "could not build the upstream request", start)
		writeError(w, http.StatusBadGateway, "upstream_unavailable", "could not build the upstream request")
		return
	}
	applyProviderHeaders(req.Header, provider.Compat)
	setProviderAuth(req.Header, provider, upstreamKey.APIKey.Reveal())

	resp, err := s.client.Do(req)
	if err != nil {
		status := statusForError(err)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "video-task", "video", false, nil, status, false, 0, 0, 0, err.Error(), start)
		s.writeDispatchError(w, err, status)
		return
	}
	defer resp.Body.Close()

	fake := &delivery{provider: provider, key: upstreamKey, model: domain.Model{ModelID: "video:" + task.UpstreamTaskID}}
	_ = writeResponse(w, resp, nil)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "video-task", "video", false, fake, resp.StatusCode, false, 0, 0, 0, "", start)
}
