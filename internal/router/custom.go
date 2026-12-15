package router

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gorizon-router/internal/clientip"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/requestid"
)

func hasDotSegment(path string) bool {
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return true
		}
	}
	return false
}

// maxReplayBody bounds the custom request kept in memory for a key retry.
const maxReplayBody = 1 << 20

// replayableBody buffers a small body of known length when another key exists to
// retry with. Otherwise it returns nil and the body is streamed.
func (s *Server) replayableBody(r *http.Request, providerID int64) ([]byte, func()) {
	none := func() {}
	if r.ContentLength < 0 || r.ContentLength > maxReplayBody || len(s.cache.ProviderKeys(providerID)) < 2 {
		return nil, none
	}
	slots := s.bodyLimiter.slotCount(r.ContentLength)
	if !s.bodyLimiter.acquire(r.Context(), slots) {
		return nil, none
	}
	release := func() { s.bodyLimiter.release(slots) }
	data, err := io.ReadAll(r.Body)
	if err != nil {
		// What was read is gone, so the upstream request fails on the same error.
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(data), errorReader{err}))
		release()
		return nil, none
	}
	if data == nil {
		data = []byte{}
	}
	return data, release
}

type errorReader struct{ err error }

func (e errorReader) Read([]byte) (int, error) { return 0, e.err }

// handleCustom forwards a registered prefix to its provider with the client's
// auth, limits and proxy rules applied and the body untouched.
func (s *Server) handleCustom(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	if s.routes == nil {
		s.logRejection(key, r, "custom", "chat", false, http.StatusNotFound, "custom route not found", start)
		writeError(w, http.StatusNotFound, "route_not_found", "custom route not found")
		return
	}
	route, suffix, ok := s.routes.Match(r.URL.Path)
	if !ok {
		s.logRejection(key, r, "custom", "chat", false, http.StatusNotFound, "custom route not found", start)
		writeError(w, http.StatusNotFound, "route_not_found", "custom route not found")
		return
	}
	// A restricted key must be granted a custom route explicitly; otherwise
	// arbitrary passthrough would bypass the model ACL.
	if len(key.AllowedModels) > 0 && !key.AllowsModel("custom:"+route.Prefix) {
		s.logRejection(key, r, "custom:"+route.Prefix, "chat", false, http.StatusForbidden, "this key may not call "+route.Prefix, start)
		writeError(w, http.StatusForbidden, "model_not_allowed", "this key may not call "+route.Prefix)
		return
	}
	if hasDotSegment(suffix) {
		s.logRejection(key, r, "custom:"+route.Prefix, "chat", false, http.StatusBadRequest, "custom route paths must not contain dot segments", start)
		writeError(w, http.StatusBadRequest, "invalid_path", "custom route paths must not contain dot segments")
		return
	}
	provider, ok := s.cache.Provider(route.ProviderID)
	if !ok {
		s.logRejection(key, r, "custom:"+route.Prefix, "chat", false, http.StatusNotFound, "provider of the custom route is gone", start)
		writeError(w, http.StatusNotFound, "route_not_found", "provider of the custom route is gone")
		return
	}
	upstreamKey, err := s.keys.AcquireWhere(provider.ID, func(candidate domain.ProviderKey) bool {
		return !s.quotaExhausted(candidate)
	})
	if err != nil {
		status := statusForError(err)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "custom:"+route.Prefix, "chat", false, nil, status, false, 0, 0, 0, err.Error(), start)
		s.writeDispatchError(w, err, status)
		return
	}

	target := endpoint.Join(provider.BaseURL, provider.Compat.UpstreamPath(suffix))
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.customBody)
	replay, release := s.replayableBody(r, provider.ID)
	defer release()
	tried := map[int64]bool{}
	var (
		resp   *http.Response
		cancel context.CancelFunc
	)
	for {
		tried[upstreamKey.ID] = true
		var ctx context.Context
		ctx, cancel = context.WithCancel(r.Context())
		var body io.Reader = r.Body
		if replay != nil {
			body = bytes.NewReader(replay)
		}
		req, err := http.NewRequestWithContext(
			proxy.WithRoute(ctx, routeFor(provider, upstreamKey)),
			r.Method, target, body,
		)
		if err != nil {
			cancel()
			s.logRejection(key, r, "custom:"+route.Prefix, "chat", false, http.StatusBadGateway, "could not build the upstream request", start)
			writeError(w, http.StatusBadGateway, "upstream_unavailable", "could not build the upstream request")
			return
		}
		req.ContentLength = r.ContentLength
		copyRequestHeaders(req.Header, r.Header)
		applyProviderHeaders(req.Header, provider.Compat)
		req.Header.Del("Host")
		req.Header.Del("Accept-Encoding")
		setProviderAuth(req.Header, provider, upstreamKey.APIKey.Reveal())

		timedOut := &atomic.Bool{}
		timer := time.AfterFunc(s.headerTimeoutValue(), func() {
			timedOut.Store(true)
			cancel()
		})
		resp, err = s.client.Do(req)
		timer.Stop()
		if timedOut.Load() {
			cancel()
			if resp != nil && resp.Body != nil {
				resp.Body.Close()
			}
			resp = nil
			err = fmt.Errorf("%w: waiting for upstream headers", errFirstByteTimeout)
		}
		if err != nil {
			cancel()
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				s.logRejection(key, r, "custom:"+route.Prefix, "chat", false, http.StatusRequestEntityTooLarge, "custom request body exceeds the limit", start)
				writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "custom request body exceeds the limit")
				return
			}
			if timedOut.Load() {
				err = fmt.Errorf("%w: waiting for upstream headers", errFirstByteTimeout)
			}
			status := statusForError(err)
			s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "custom:"+route.Prefix, "chat", false, nil, status, false, 0, 0, 0, err.Error(), start)
			s.writeDispatchError(w, err, status)
			return
		}
		if replay == nil || !retriableKeyStatus(resp.StatusCode) {
			break
		}
		// These statuses mean the provider did not run the request, so another key
		// may. The current answer is kept when no other key is left.
		next, nextErr := s.keys.AcquireWhere(provider.ID, func(candidate domain.ProviderKey) bool {
			return !tried[candidate.ID] && !s.quotaExhausted(candidate)
		})
		if nextErr != nil {
			break
		}
		s.keys.Report(provider.ID, upstreamKey.ID, resp.StatusCode, resp.Header)
		s.quotas.Observe(upstreamKey.ID, quota.ParseHeaders(resp.Header, s.now()))
		s.quotas.Record(upstreamKey.ID, 0)
		cancel()
		closeBody(resp.Body)
		upstreamKey = next
	}
	defer cancel()
	resp.Body = newIdleBody(resp.Body, s.streamIdleTimeout(), cancel)
	defer resp.Body.Close()

	s.keys.Report(provider.ID, upstreamKey.ID, resp.StatusCode, resp.Header)
	s.quotas.Observe(upstreamKey.ID, quota.ParseHeaders(resp.Header, s.now()))
	s.quotas.Record(upstreamKey.ID, 0)

	// Custom routes mirror the main path: a throttle needs a Retry-After for
	// the client and counts against the provider, like any other upstream fault.
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		if resp.Header.Get("Retry-After") == "" {
			wait := s.keyRetryAfter(provider.ID, map[int64]bool{upstreamKey.ID: true})
			resp.Header.Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
		}
		s.breakerFailure(provider.ID, "429")
	case resp.StatusCode >= http.StatusInternalServerError:
		s.breakerFailure(provider.ID, "5xx")
	default:
		s.breakerSuccess(provider.ID)
	}

	fake := &delivery{provider: provider, key: upstreamKey, model: domain.Model{ModelID: "custom:" + route.Prefix}}
	_ = writeResponse(w, resp, nil)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "custom:"+route.Prefix, "chat", false, fake, resp.StatusCode, false, 0, 0, 0, "", start)
}
