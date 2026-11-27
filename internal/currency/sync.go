package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gorizon-router/internal/netguard"
)

// DefaultSyncInterval is the daily refresh cadence from the specification.
const DefaultSyncInterval = 24 * time.Hour

// ErrNotConfigured reports that no currency source is set.
var ErrNotConfigured = errors.New("currency: sync source is not configured")

// Source returns the current source configuration, so settings edits apply
// without a restart.
type Source func(context.Context) (SyncConfig, error)

// Syncer refreshes rates from the configured source and passes the converted
// result to Apply.
type Syncer struct {
	client     *http.Client
	source     Source
	interval   time.Duration
	targetBase func() string
	apply      func(context.Context, *Converter, time.Time) error
}

// NewSyncer builds a syncer. A nil client uses the guarded default client.
func NewSyncer(client *http.Client, source Source, interval time.Duration, targetBase func() string, apply func(context.Context, *Converter, time.Time) error) *Syncer {
	if client == nil {
		client = defaultSyncClient
	}
	if interval <= 0 {
		interval = DefaultSyncInterval
	}
	if targetBase == nil {
		targetBase = func() string { return "" }
	}
	return &Syncer{client: client, source: source, interval: interval, targetBase: targetBase, apply: apply}
}

var defaultSyncClient = netguard.Client(15 * time.Second)

// Configured reports whether a source URL is set, without fetching anything.
// A configured source that never synced has no rates at all, which the admin
// status has to report as stale rather than fresh.
func (s *Syncer) Configured(ctx context.Context) bool {
	if s == nil || s.source == nil {
		return false
	}
	cfg, err := s.source(ctx)
	if err != nil || cfg.Validate() != nil {
		return false
	}
	return cfg.URL != ""
}

// SyncOnce fetches the rates and applies them.
func (s *Syncer) SyncOnce(ctx context.Context) error {
	if s.source == nil {
		return ErrNotConfigured
	}
	cfg, err := s.source(ctx)
	if err != nil {
		return fmt.Errorf("currency: load sync source: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if cfg.URL == "" {
		return ErrNotConfigured
	}
	body, err := s.fetch(ctx, cfg.URL)
	if err != nil {
		return err
	}
	sourceBase, rates, err := parseRates(cfg, body)
	if err != nil {
		return err
	}
	target := strings.ToUpper(strings.TrimSpace(s.targetBase()))
	if target == "" {
		target = sourceBase
	}
	rebased, err := Rebase(sourceBase, rates, target)
	if err != nil {
		return err
	}
	converter, err := New(target, rebased)
	if err != nil {
		return err
	}
	if s.apply == nil {
		return fmt.Errorf("currency: sync has no apply callback")
	}
	if err := s.apply(ctx, converter, time.Now()); err != nil {
		return fmt.Errorf("currency: apply synced rates: %w", err)
	}
	return nil
}

const (
	// syncUserAgent identifies the client. The CBR endpoint answers 403 to the
	// default Go user agent, so a sync without a name never sees rates.
	syncUserAgent = "gorizon-router (+https://github.com/nimero/gorizon-router)"
	syncAccept    = "application/json, application/xml, text/xml, */*"
	syncAttempts  = 3
	syncBackoff   = 200 * time.Millisecond
)

// statusError is a non-200 answer from the sync endpoint.
type statusError struct {
	host   string
	code   int
	status string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("currency: %s returned %s", e.host, e.status)
}

func (s *Syncer) fetch(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	delay := syncBackoff
	for attempt := 1; attempt <= syncAttempts; attempt++ {
		body, err := s.fetchOnce(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if attempt == syncAttempts || !retryableSyncError(err) || ctx.Err() != nil {
			break
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("currency: sync interrupted: %w", ctx.Err())
		case <-timer.C:
		}
		delay *= 2
	}
	return nil, lastErr
}

// retryableSyncError reports a failure worth one more attempt: a transport
// error, a throttle or a server-side fault. A 4xx from a healthy endpoint is a
// configuration problem and retrying it only wastes the operator's time.
func retryableSyncError(err error) bool {
	var statusErr *statusError
	if errors.As(err, &statusErr) {
		return statusErr.code == http.StatusTooManyRequests || statusErr.code >= http.StatusInternalServerError
	}
	return !errors.Is(err, ErrNotConfigured)
}

func (s *Syncer) fetchOnce(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("currency: build sync request for %s: %w", hostOf(rawURL), withoutURL(err))
	}
	req.Header.Set("User-Agent", syncUserAgent)
	req.Header.Set("Accept", syncAccept)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("currency: sync request to %s: %w", req.URL.Host, withoutURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
		return nil, &statusError{host: req.URL.Host, code: resp.StatusCode, status: resp.Status}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("currency: read sync response: %w", err)
	}
	return body, nil
}

// hostOf names an endpoint without its path or query: a sync URL often carries
// an API key in the query string.
func hostOf(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "the configured endpoint"
	}
	return parsed.Host
}

// withoutURL drops the *url.Error wrapper, whose message repeats the full URL
// with its query string.
func withoutURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		return urlErr.Err
	}
	return err
}

func parseRates(cfg SyncConfig, body []byte) (string, map[string]float64, error) {
	if cfg.Format == "" || cfg.Format == "json" {
		var payload struct {
			Base  string             `json:"base"`
			Rates map[string]float64 `json:"rates"`
		}
		if err := json.Unmarshal(body, &payload); err != nil {
			return "", nil, fmt.Errorf("currency: decode sync response: %w", err)
		}
		base := strings.ToUpper(strings.TrimSpace(payload.Base))
		if base == "" {
			return "", nil, fmt.Errorf("currency: sync response has no base")
		}
		return base, payload.Rates, nil
	}
	return ParseXMLRates(body, cfg)
}

// Rebase converts source-base rates into target-base rates.
func Rebase(sourceBase string, rates map[string]float64, targetBase string) (map[string]float64, error) {
	sourceBase = strings.ToUpper(strings.TrimSpace(sourceBase))
	targetBase = strings.ToUpper(strings.TrimSpace(targetBase))
	if sourceBase == "" || targetBase == "" {
		return nil, fmt.Errorf("currency: rebase needs source and target bases")
	}
	targetRate := 1.0
	if targetBase != sourceBase {
		var ok bool
		targetRate, ok = rates[targetBase]
		if !ok || targetRate <= 0 {
			return nil, fmt.Errorf("currency: source has no rate for %s", targetBase)
		}
	}
	out := make(map[string]float64, len(rates)+1)
	for code, rate := range rates {
		if rate <= 0 {
			continue
		}
		out[strings.ToUpper(code)] = rate / targetRate
	}
	if sourceBase != targetBase {
		out[sourceBase] = 1 / targetRate
	}
	out[targetBase] = 1
	return out, nil
}

// Run syncs immediately, then every interval until ctx is cancelled. A
// failure is logged and never stops the worker.
func (s *Syncer) Run(ctx context.Context) {
	s.sync(ctx)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sync(ctx)
		}
	}
}

func (s *Syncer) sync(ctx context.Context) {
	if err := s.SyncOnce(ctx); err != nil && !errors.Is(err, ErrNotConfigured) {
		slog.Warn("currency: rate sync failed", "error", err)
	}
}
