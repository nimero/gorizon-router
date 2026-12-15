package router

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/endpoint"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
)

var (
	errFirstByteTimeout = errors.New("router: upstream first byte timeout")
	errNoRoute          = errors.New("router: no route for the requested model")
)

// breakerOpenError reports that every remaining target is in an open breaker.
type breakerOpenError struct {
	wait time.Duration
}

func (e *breakerOpenError) Error() string {
	return "router: all upstream providers are temporarily unavailable"
}

type delivery struct {
	resp             *http.Response
	first            []byte
	cancel           context.CancelFunc
	provider         domain.Provider
	key              domain.ProviderKey
	model            domain.Model
	ttft             time.Duration
	hideUsage        bool
	firstContent     time.Duration
	subProvider      string
	upstreamProtocol domain.APIProtocol
	upstreamPath     string
	routeReason      string
	fallbackTrail    string
	usage            func() (int64, int64)
}

// dispatch tries the candidate models in order. A pool kill switch stops the
// attempt chain: falling through to another provider would hide the block.
func (s *Server) dispatch(r *http.Request, body io.ReadSeeker, shape requestShape, attempts []domain.Model) (*delivery, int, string, error) {
	var lastErr error
	var trail attemptTrail
	var nearestOpen time.Duration
	tried := make(map[int64]bool)
	triedProviders := 0
	for i, model := range attempts {
		provider, ok := s.cache.Provider(model.ProviderID)
		if !ok {
			continue
		}
		if s.breaker != nil {
			if snapshot := s.breaker.Snapshot(provider.ID); snapshot.State == breaker.StateOpen {
				if snapshot.RetryAfter > 0 && (nearestOpen == 0 || snapshot.RetryAfter < nearestOpen) {
					nearestOpen = snapshot.RetryAfter
				}
				trail.add(provider, model, "provider paused, retry in "+snapshot.RetryAfter.Round(time.Second).String())
				continue
			}
		}
		guardFirstByte := shape.Stream && i < len(attempts)-1
		headerGuard := i < len(attempts)-1
		firstByte := model.FirstByte
		if firstByte <= 0 {
			firstByte = s.firstByteTimeout()
		}
		retries := model.Retries
		if retries == 0 {
			retries = s.defaultRetries()
		}
		triedProviders++
		d, err := s.tryProvider(r, body, shape, provider, model, guardFirstByte, headerGuard, firstByte, tried)
		for attempt := 1; err != nil && attempt <= retries && retryableFailure(err); attempt++ {
			trail.add(provider, model, describeAttemptError(err)+", retry "+strconv.Itoa(attempt))
			if !sleepContext(r.Context(), retryPause) {
				break
			}
			for _, key := range s.cache.ProviderKeys(provider.ID) {
				delete(tried, key.ID)
			}
			d, err = s.tryProvider(r, body, shape, provider, model, guardFirstByte, headerGuard, firstByte, tried)
		}
		if err != nil {
			lastErr = err
			trail.add(provider, model, describeAttemptError(err))
			if errors.Is(err, proxy.ErrKillSwitchTriggered) {
				return nil, triedProviders, trail.String(), err
			}
			continue
		}
		d.model = model
		d.fallbackTrail = trail.String()
		return d, triedProviders, trail.String(), nil
	}
	if lastErr == nil {
		if nearestOpen > 0 {
			return nil, triedProviders, trail.String(), &breakerOpenError{wait: nearestOpen}
		}
		lastErr = errNoRoute
	}
	return nil, triedProviders, trail.String(), lastErr
}

type attemptTrail []string

func (t *attemptTrail) add(provider domain.Provider, model domain.Model, reason string) {
	*t = append(*t, provider.Name+"/"+model.PublicID()+": "+reason)
}

func (t attemptTrail) String() string { return strings.Join(t, "; ") }

type connectError struct{ err error }

func (e *connectError) Error() string { return e.err.Error() }

func (e *connectError) Unwrap() error { return e.err }

const retryPause = 250 * time.Millisecond

// retryableFailure excludes timeouts: waiting again only spends the request's time.
func retryableFailure(err error) bool {
	var status *upstreamStatusError
	var connect *connectError
	return errors.As(err, &status) || errors.As(err, &connect)
}

func sleepContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

type upstreamStatusError struct {
	status int
	msg    string
}

func (e *upstreamStatusError) Error() string { return e.msg }

// describeAttemptError never echoes upstream text, which can carry hosts or request details.
func describeAttemptError(err error) string {
	var status *upstreamStatusError
	var retry *retryAfterError
	var open *breakerOpenError
	switch {
	case errors.As(err, &status):
		return fmt.Sprintf("upstream answered %d", status.status)
	case errors.As(err, &retry):
		if retry.status > 0 {
			return fmt.Sprintf("no usable key, last answer %d", retry.status)
		}
		return "no usable key"
	case errors.As(err, &open):
		return "provider paused"
	case errors.Is(err, errFirstByteTimeout), errors.Is(err, context.DeadlineExceeded):
		return "timed out waiting for the upstream"
	case errors.Is(err, proxy.ErrKillSwitchTriggered):
		return "pool kill switch"
	default:
		return "connection failed"
	}
}

// tryProvider walks the provider's live keys. A rate-limited or rejected key
// is reported and replaced with the next one before the next provider is tried.
func (s *Server) tryProvider(r *http.Request, body io.ReadSeeker, shape requestShape, provider domain.Provider, model domain.Model, guardFirstByte, headerGuard bool, firstByte time.Duration, tried map[int64]bool) (*delivery, error) {
	body, shape, err := withUpstreamModel(body, shape, model.ModelID)
	if err != nil {
		return nil, err
	}
	body, shape, err = s.translateRequest(body, shape, provider)
	if err != nil {
		return nil, err
	}
	body, shape, err = applyUpstreamPolicy(body, shape, model.Upstream)
	if err != nil {
		return nil, err
	}
	plainBody, plainShape := body, shape
	body, shape, askedUsage, err := requestStreamUsage(body, shape, provider)
	if err != nil {
		return nil, err
	}
	body, shape, err = applyProviderCompat(body, shape, provider.Compat)
	if err != nil {
		return nil, err
	}
	// A compat profile may strip the option again.
	askedUsage = askedUsage && streamIncludesUsage(shape.Raw)
	lastKeyStatus := 0
	for {
		key, err := s.keys.AcquireWhere(provider.ID, func(candidate domain.ProviderKey) bool {
			return !tried[candidate.ID] && !s.quotaExhausted(candidate)
		})
		if err != nil {
			if errors.Is(err, keypool.ErrNoKeyAvailable) {
				s.metrics.ObserveUpstreamError(provider.ID, "429")
				wait := s.keyRetryAfter(provider.ID, tried)
				return nil, &retryAfterError{wait: wait, status: lastKeyStatus, err: err}
			}
			return nil, err
		}
		tried[key.ID] = true
		if s.breaker != nil {
			allowed, wait := s.breaker.Allow(provider.ID)
			if !allowed {
				return nil, &breakerOpenError{wait: wait}
			}
		}

		start := time.Now()
		var (
			ctx      context.Context
			cancel   context.CancelFunc
			timer    *time.Timer
			timedOut *atomic.Bool
		)
		if shape.Stream {
			ctx, cancel = context.WithCancel(r.Context())
			timeout := s.headerTimeoutValue()
			if guardFirstByte && firstByte < timeout {
				timeout = firstByte
			}
			timedOut = &atomic.Bool{}
			timer = time.AfterFunc(timeout, func() {
				timedOut.Store(true)
				cancel()
			})
		} else {
			ctx, cancel = context.WithTimeout(r.Context(), s.upstream)
			if headerGuard {
				timedOut = &atomic.Bool{}
				timer = time.AfterFunc(s.headerTimeoutValue(), func() {
					timedOut.Store(true)
					cancel()
				})
			}
		}
		resp, err := s.send(ctx, r, body, shape, provider, key, model)
		if timer != nil {
			timer.Stop()
			if timedOut.Load() {
				cancel()
				if resp != nil && resp.Body != nil {
					resp.Body.Close()
				}
				s.metrics.ObserveUpstreamError(provider.ID, "timeout")
				s.keys.Note(provider.ID, key.ID, "timeout")
				if guardFirstByte && firstByte < s.headerTimeoutValue() {
					s.breakerAbort(provider.ID)
				} else {
					s.breakerFailure(provider.ID, "timeout")
				}
				delete(tried, key.ID)
				return nil, fmt.Errorf("%w: waiting for upstream headers", errFirstByteTimeout)
			}
		}
		if err != nil {
			cancel()
			unreachable := false
			if r.Context().Err() != nil || errors.Is(err, context.Canceled) {
				s.breakerAbort(provider.ID)
			} else {
				if errors.Is(err, proxy.ErrKillSwitchTriggered) {
					s.metrics.ObserveUpstreamError(provider.ID, "killswitch")
				} else if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errFirstByteTimeout) {
					s.metrics.ObserveUpstreamError(provider.ID, "timeout")
					s.keys.Note(provider.ID, key.ID, "timeout")
					s.breakerFailure(provider.ID, "timeout")
				} else {
					s.metrics.ObserveUpstreamError(provider.ID, "connect")
					s.keys.Note(provider.ID, key.ID, "connect")
					s.breakerFailure(provider.ID, "connect")
					unreachable = true
				}
			}
			if unreachable {
				return nil, &connectError{err: err}
			}
			return nil, err
		}

		if askedUsage && rejectedStreamUsage(resp) {
			cancel()
			closeBody(resp.Body)
			s.breakerAbort(provider.ID)
			body, shape, err = applyProviderCompat(plainBody, plainShape, provider.Compat)
			if err != nil {
				return nil, err
			}
			askedUsage = false
			delete(tried, key.ID)
			continue
		}

		s.keys.Note(provider.ID, key.ID, strconv.Itoa(resp.StatusCode))
		if retriableKeyStatus(resp.StatusCode) {
			lastKeyStatus = resp.StatusCode
			if resp.StatusCode == http.StatusTooManyRequests {
				s.metrics.ObserveUpstreamError(provider.ID, "429")
			} else {
				s.metrics.ObserveUpstreamError(provider.ID, "401")
			}
			s.keys.Report(provider.ID, key.ID, resp.StatusCode, resp.Header)
			s.breakerSuccess(provider.ID)
			cancel()
			closeBody(resp.Body)
			continue
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
			cancel()
			resp.Body.Close()
			s.metrics.ObserveUpstreamError(provider.ID, "5xx")
			s.breakerFailure(provider.ID, "5xx")
			delete(tried, key.ID)
			message := fmt.Sprintf("router: upstream %s returned %d", provider.Name, resp.StatusCode)
			if trimmed := strings.TrimSpace(string(detail)); trimmed != "" {
				message += ": " + trimmed
			}
			return nil, &upstreamStatusError{status: resp.StatusCode, msg: message}
		}

		s.keys.Report(provider.ID, key.ID, resp.StatusCode, resp.Header)
		s.quotas.Observe(key.ID, quota.ParseHeaders(resp.Header, s.now()))
		s.recordTTFT(provider.ID, time.Since(start))

		if shape.Stream {
			resp.Body = newIdleBody(resp.Body, s.streamIdleTimeout(), cancel)
		}

		var first []byte
		if guardFirstByte {
			first, err = readFirstByte(resp.Body, firstByte)
			if err != nil {
				cancel()
				// A concurrent Read is still inside the body: draining it here
				// would race, so only cancel and close.
				resp.Body.Close()
				if r.Context().Err() != nil {
					s.breakerAbort(provider.ID)
				} else {
					s.metrics.ObserveUpstreamError(provider.ID, "timeout")
					s.keys.Note(provider.ID, key.ID, "timeout")
					s.breakerAbort(provider.ID)
					delete(tried, key.ID)
				}
				return nil, fmt.Errorf("%w: %v", errFirstByteTimeout, err)
			}
		}
		// Headers prove the provider is reachable but not that it answers. When
		// the first byte is guarded, the timeout above must keep counting.
		s.breakerSuccess(provider.ID)
		return &delivery{
			resp:             resp,
			first:            first,
			cancel:           cancel,
			provider:         provider,
			key:              key,
			ttft:             time.Since(start),
			subProvider:      subProviderFromHeader(resp.Header),
			upstreamProtocol: upstreamProtocol(provider),
			upstreamPath:     upstreamPath(r.URL.Path, shape),
			hideUsage:        askedUsage && shape.ClientPath == chatCompletionsPath && shape.ClientProtocol != domain.ProtocolAnthropic,
		}, nil
	}
}

// poolRetryAfter returns the nearest cooldown among untried, unexhausted keys,
// or at least one second when none are left.
func (s *Server) keyRetryAfter(providerID int64, tried map[int64]bool) time.Duration {
	if s.keys != nil {
		if wait, ok := s.keys.RetryAfterWhere(providerID, func(candidate domain.ProviderKey) bool {
			return !s.quotaExhausted(candidate)
		}); ok && wait > 0 {
			return wait
		}
	}
	if s.quotas == nil || s.cache == nil {
		return time.Second
	}
	now := s.now()
	var nearest time.Duration
	for _, key := range s.cache.ProviderKeys(providerID) {
		if tried[key.ID] || !s.quotaExhausted(key) {
			continue
		}
		snapshot, ok := s.quotas.Snapshot(key.ID)
		if !ok || snapshot.WindowResetsAt.IsZero() {
			continue
		}
		wait := snapshot.WindowResetsAt.Sub(now)
		if wait <= 0 {
			continue
		}
		if nearest == 0 || wait < nearest {
			nearest = wait
		}
	}
	if nearest < time.Second {
		return time.Second
	}
	return nearest
}

// retryAfterError carries the nearest cooldown end for a 429 response.
type retryAfterError struct {
	wait   time.Duration
	status int
	err    error
}

func (e *retryAfterError) Error() string { return e.err.Error() }

func (e *retryAfterError) Unwrap() error { return e.err }

func retryAfterDuration(err error) (time.Duration, bool) {
	var retry *retryAfterError
	if errors.As(err, &retry) {
		return retry.wait, true
	}
	return 0, false
}

func (s *Server) quotaExhausted(key domain.ProviderKey) bool {
	return s.quotas != nil && s.quotas.Exhausted(key)
}

func retriableKeyStatus(status int) bool {
	return status == http.StatusTooManyRequests ||
		status == http.StatusUnauthorized ||
		status == http.StatusPaymentRequired
}

// breakerFailure counts an upstream fault. A request that never reached the
// upstream must use breakerAbort, which leaves the history alone.
func (s *Server) breakerFailure(providerID int64, reason string) {
	if s.breaker != nil {
		s.breaker.RecordFailureReason(providerID, reason)
	}
}

func (s *Server) breakerSuccess(providerID int64) {
	if s.breaker != nil {
		s.breaker.RecordSuccess(providerID)
	}
}

func (s *Server) breakerAbort(providerID int64) {
	if s.breaker != nil {
		s.breaker.Release(providerID)
	}
}

func (s *Server) send(ctx context.Context, r *http.Request, body io.ReadSeeker, shape requestShape, provider domain.Provider, key domain.ProviderKey, model domain.Model) (*http.Response, error) {
	var requestBody io.Reader = body
	if upload, ok := body.(*multipartBody); ok {
		requestBody = upload.section()
	} else if _, err := body.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("router: rewind body: %w", err)
	}

	target := endpoint.Join(provider.BaseURL, provider.Compat.UpstreamPath(upstreamPath(r.URL.Path, shape)))
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}

	route := proxy.Route{ProviderID: provider.ID}
	if provider.ProxyPoolID != nil {
		route.PoolID = *provider.ProxyPoolID
	}
	if key.StickyProxyID != nil {
		route.StickyProxyID = *key.StickyProxyID
	}

	req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, route), r.Method, target, requestBody)
	if err != nil {
		return nil, fmt.Errorf("router: build upstream request: %w", err)
	}
	if shape.Size > 0 {
		req.ContentLength = shape.Size
	}
	copyRequestHeaders(req.Header, r.Header)
	applyProviderHeaders(req.Header, provider.Compat)
	for name, value := range model.Upstream.ExtraHeaders {
		req.Header.Set(name, value)
	}
	if name := provider.Compat.SessionHeader; name != "" && req.Header.Get(name) == "" {
		req.Header.Set(name, conversationSessionID(r, shape.Raw))
	}
	req.Header.Del("Host")
	if upstreamProtocol(provider) == domain.ProtocolAnthropic {
		if req.Header.Get("Anthropic-Version") == "" {
			req.Header.Set("Anthropic-Version", "2023-06-01")
		}
	} else {
		req.Header.Del("Anthropic-Version")
		req.Header.Del("Anthropic-Beta")
	}
	// Let the transport negotiate and decode gzip itself. Forwarding a client's
	// br/zstd request would put an encoded body into the shared response cache.
	req.Header.Del("Accept-Encoding")
	setProviderAuth(req.Header, provider, key.APIKey.Reveal())

	return s.client.Do(req)
}

func subProviderFromHeader(h http.Header) string {
	for _, name := range []string{"X-Provider", "X-OpenRouter-Provider", "X-Generated-By"} {
		if value := strings.TrimSpace(h.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func routeFor(provider domain.Provider, key domain.ProviderKey) proxy.Route {
	route := proxy.Route{ProviderID: provider.ID}
	if provider.ProxyPoolID != nil {
		route.PoolID = *provider.ProxyPoolID
	}
	if key.StickyProxyID != nil {
		route.StickyProxyID = *key.StickyProxyID
	}
	return route
}

func setProviderAuth(h http.Header, provider domain.Provider, secret string) {
	h.Del("Authorization")
	h.Del("x-api-key")
	h.Del("x-goog-api-key")
	if header, value, ok := provider.Compat.Auth(secret); ok {
		h.Set(header, value)
		return
	}
	scheme := provider.AuthScheme
	if scheme == "" {
		scheme = domain.DefaultAuthSchemeForProtocol(provider.Type, upstreamProtocol(provider))
	}
	switch scheme {
	case domain.AuthNone:
		return
	case domain.AuthXAPIKey:
		h.Set("x-api-key", secret)
	case domain.AuthXGoogAPIKey:
		h.Set("x-goog-api-key", secret)
	default:
		h.Set("Authorization", "Bearer "+secret)
	}
}

func applyProviderHeaders(h http.Header, cfg domain.CompatConfig) {
	for name, value := range cfg.ExtraHeaders {
		h.Set(name, value)
	}
}

// readFirstByte waits for the first body byte under the TTFT budget. With a
// fallback available, a silent upstream is cancelled early.
func readFirstByte(body io.Reader, timeout time.Duration) ([]byte, error) {
	type result struct {
		data []byte
		err  error
	}
	buf := make([]byte, 32*1024)
	done := make(chan result, 1)
	go func() {
		n, err := io.ReadAtLeast(body, buf, 1)
		done <- result{data: buf[:n], err: err}
	}()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case res := <-done:
		return res.data, res.err
	case <-timer.C:
		return nil, errFirstByteTimeout
	}
}

func writeResponse(w http.ResponseWriter, resp *http.Response, first []byte) error {
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	write := func(p []byte) error {
		if _, err := w.Write(p); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	}

	if len(first) > 0 {
		if err := write(first); err != nil {
			return err
		}
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if writeErr := write(buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

var hopHeaders = map[string]bool{
	"Connection":          true,
	"Proxy-Connection":    true,
	"Keep-Alive":          true,
	"Proxy-Authenticate":  true,
	"Proxy-Authorization": true,
	"Te":                  true,
	"Trailer":             true,
	"Transfer-Encoding":   true,
	"Upgrade":             true,
	// Cookies are not part of the API boundary: a client cookie must not
	// reach a provider, and a provider cookie must not land on the router.
	"Cookie":     true,
	"Set-Cookie": true,
}

// clientHeaders carry provenance or browser context that the router owns. A
// client must not tell a provider its address, origin, or fetch metadata.
var clientHeaders = map[string]bool{
	"Forwarded":      true,
	"X-Real-Ip":      true,
	"True-Client-Ip": true,
	"X-Request-Id":   true,
	"Via":            true,
	"Origin":         true,
	"Referer":        true,
}

var clientHeaderPrefixes = []string{"X-Forwarded-", "Cf-", "Sec-Fetch-", "Sec-Ch-"}

// responseHeaders would duplicate the router's own CORS or transport policy.
var responseHeaders = map[string]bool{
	"Alt-Svc":                   true,
	"Server":                    true,
	"Strict-Transport-Security": true,
	"X-Gorizon-Provider":        true,
	"X-Gorizon-Key-Id":          true,
	"X-Gorizon-Attempts":        true,
	"X-Gorizon-Cache":           true,
	"X-Gorizon-Cost":            true,
	"X-Request-Id":              true,
}

func copyRequestHeaders(dst, src http.Header) {
	drop := connectionTokens(src)
	for name, values := range src {
		canonical := http.CanonicalHeaderKey(name)
		if hopHeaders[canonical] || clientHeaders[canonical] || drop[canonical] {
			continue
		}
		if hasPrefix(canonical, clientHeaderPrefixes) {
			continue
		}
		for _, value := range values {
			dst.Add(name, value)
		}
	}
}

func copyResponseHeaders(dst, src http.Header) {
	drop := connectionTokens(src)
	for name, values := range src {
		canonical := http.CanonicalHeaderKey(name)
		if hopHeaders[canonical] || responseHeaders[canonical] || drop[canonical] {
			continue
		}
		if strings.HasPrefix(canonical, "Access-Control-") {
			continue
		}
		for _, value := range values {
			dst.Add(name, value)
		}
	}
}

func hasPrefix(value string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

// connectionTokens lists the headers a hop declared connection-scoped.
func connectionTokens(header http.Header) map[string]bool {
	tokens := map[string]bool{}
	for _, value := range header.Values("Connection") {
		for _, token := range strings.Split(value, ",") {
			if token = strings.TrimSpace(token); token != "" {
				tokens[http.CanonicalHeaderKey(token)] = true
			}
		}
	}
	return tokens
}

func closeBody(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, 4<<10))
	body.Close()
}

// idleBody cancels the upstream request when no bytes arrive for idle.
type idleBody struct {
	body  io.ReadCloser
	timer *time.Timer
	idle  time.Duration
}

func newIdleBody(body io.ReadCloser, idle time.Duration, cancel context.CancelFunc) *idleBody {
	b := &idleBody{body: body, idle: idle}
	b.timer = time.AfterFunc(idle, cancel)
	return b
}

func (b *idleBody) Read(p []byte) (int, error) {
	b.timer.Reset(b.idle)
	return b.body.Read(p)
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	return b.body.Close()
}
