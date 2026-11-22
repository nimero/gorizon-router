package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"gorizon-router/internal/netguard"
)

// DefaultSyncInterval is the daily refresh cadence from the specification.
const DefaultSyncInterval = 24 * time.Hour

// Syncer refreshes rates from a configurable HTTP endpoint and passes the
// result to Apply, which persists it.
type Syncer struct {
	client   *http.Client
	url      string
	interval time.Duration
	apply    func(context.Context, *Converter) error
}

// NewSyncer builds a syncer. The endpoint must answer
// {"base":"USD","rates":{"EUR":1.1}}.
func NewSyncer(client *http.Client, url string, interval time.Duration, apply func(context.Context, *Converter) error) *Syncer {
	if client == nil {
		client = netguard.Client(10 * time.Second)
	}
	if interval <= 0 {
		interval = DefaultSyncInterval
	}
	return &Syncer{client: client, url: url, interval: interval, apply: apply}
}

// SyncOnce fetches the rates and applies them.
func (s *Syncer) SyncOnce(ctx context.Context) error {
	if s.url == "" {
		return fmt.Errorf("currency: sync URL is not configured")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.url, nil)
	if err != nil {
		return fmt.Errorf("currency: build sync request: %w", err)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("currency: sync request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("currency: sync endpoint returned %s", resp.Status)
	}

	var cfg struct {
		Base  string             `json:"base"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&cfg); err != nil {
		return fmt.Errorf("currency: decode sync response: %w", err)
	}
	converter, err := New(cfg.Base, cfg.Rates)
	if err != nil {
		return err
	}
	if err := s.apply(ctx, converter); err != nil {
		return fmt.Errorf("currency: apply synced rates: %w", err)
	}
	return nil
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
	if err := s.SyncOnce(ctx); err != nil {
		slog.Warn("currency: rate sync failed", "error", err)
	}
}
