package router

import (
	"context"
	"errors"
	"fmt"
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

// handleCustom forwards a registered prefix to its provider with the client's
// auth, limits and proxy rules applied, and the body streamed untouched.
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
	ctx, cancel := context.WithCancel(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, s.customBody)
	req, err := http.NewRequestWithContext(
		proxy.WithRoute(ctx, routeFor(provider, upstreamKey)),
		r.Method, target, r.Body,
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
	timer := time.AfterFunc(s.headerTimeout, func() {
		timedOut.Store(true)
		cancel()
	})
	resp, err := s.client.Do(req)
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
	defer cancel()
	resp.Body = newIdleBody(resp.Body, s.streamIdle, cancel)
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
		s.breakerFailure(provider.ID)
	case resp.StatusCode >= http.StatusInternalServerError:
		s.breakerFailure(provider.ID)
	default:
		s.breakerSuccess(provider.ID)
	}

	fake := &delivery{provider: provider, key: upstreamKey, model: domain.Model{ModelID: "custom:" + route.Prefix}}
	_ = writeResponse(w, resp, nil)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "custom:"+route.Prefix, "chat", false, fake, resp.StatusCode, false, 0, 0, 0, "", start)
}
