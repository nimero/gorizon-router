package router

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
)

// handleCustom forwards a registered prefix to its provider with the client's
// auth, limits and proxy rules applied, and the body streamed untouched.
func (s *Server) handleCustom(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	if s.routes == nil {
		writeError(w, http.StatusNotFound, "route_not_found", "custom route not found")
		return
	}
	route, suffix, ok := s.routes.Match(r.URL.Path)
	if !ok {
		writeError(w, http.StatusNotFound, "route_not_found", "custom route not found")
		return
	}
	// A restricted key must be granted a custom route explicitly; otherwise
	// arbitrary passthrough would bypass the model ACL.
	if len(key.AllowedModels) > 0 && !key.AllowsModel("custom:"+route.Prefix) {
		writeError(w, http.StatusForbidden, "model_not_allowed", "this key may not call "+route.Prefix)
		return
	}
	provider, ok := s.cache.Provider(route.ProviderID)
	if !ok {
		writeError(w, http.StatusNotFound, "route_not_found", "provider of the custom route is gone")
		return
	}
	upstreamKey, err := s.keys.Acquire(provider.ID)
	if err != nil {
		status := statusForError(err)
		s.logEvent(key, "custom:"+route.Prefix, "custom", nil, status, false, 0, 0, 0, err.Error(), start)
		s.writeDispatchError(w, err, status)
		return
	}

	target := strings.TrimRight(provider.BaseURL, "/") + suffix
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	ctx, cancel := context.WithCancel(r.Context())
	req, err := http.NewRequestWithContext(
		proxy.WithRoute(ctx, routeFor(provider, upstreamKey)),
		r.Method, target, r.Body,
	)
	if err != nil {
		cancel()
		writeError(w, http.StatusBadGateway, "upstream_unavailable", "could not build the upstream request")
		return
	}
	req.ContentLength = r.ContentLength
	copyHeaders(req.Header, r.Header)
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
	if err != nil {
		cancel()
		if timedOut.Load() {
			err = fmt.Errorf("%w: waiting for upstream headers", errFirstByteTimeout)
		}
		status := statusForError(err)
		s.logEvent(key, "custom:"+route.Prefix, "custom", nil, status, false, 0, 0, 0, err.Error(), start)
		s.writeDispatchError(w, err, status)
		return
	}
	defer cancel()
	resp.Body = newIdleBody(resp.Body, s.streamIdle, cancel)
	defer resp.Body.Close()

	s.keys.Report(provider.ID, upstreamKey.ID, resp.StatusCode, resp.Header)
	s.quotas.Observe(upstreamKey.ID, quota.ParseHeaders(resp.Header, s.now()))
	s.quotas.Record(upstreamKey.ID, 0)

	fake := &delivery{provider: provider, key: upstreamKey, model: domain.Model{ModelID: "custom:" + route.Prefix}}
	_ = writeResponse(w, resp, nil)
	s.logEvent(key, "custom:"+route.Prefix, "custom", fake, resp.StatusCode, false, 0, 0, 0, "", start)
}
