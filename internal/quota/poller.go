package quota

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"gorizon-router/internal/domain"
)

// DefaultPollInterval is the cadence at which due balance probes are checked.
const DefaultPollInterval = time.Minute

type probeSchedule struct {
	nextAt   time.Time
	failures int
}

// Poller refreshes provider key balances through the configured balance probe.
type Poller struct {
	store    *Registry
	client   *http.Client
	interval time.Duration
	now      func() time.Time

	mu       sync.Mutex
	schedule map[int64]*probeSchedule
}

// NewPoller returns a poller. A nil client uses the guarded default client.
func NewPoller(store *Registry, client *http.Client, interval time.Duration) *Poller {
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	if client == nil {
		client = defaultProbeClient
	}
	return &Poller{
		store:    store,
		client:   client,
		interval: interval,
		now:      time.Now,
		schedule: map[int64]*probeSchedule{},
	}
}

// PollOnce checks every due key exactly once. One failed provider or key does
// not stop the others.
func (p *Poller) PollOnce(ctx context.Context, providers []domain.Provider, keys []domain.ProviderKey) {
	byID := make(map[int64]domain.Provider, len(providers))
	for _, provider := range providers {
		byID[provider.ID] = provider
	}
	now := p.now()
	for _, key := range keys {
		provider, ok := byID[key.ProviderID]
		if !ok || provider.BalanceProbe.Empty() {
			continue
		}
		if key.Status != domain.KeyActive || p.store.Exhausted(key) {
			continue
		}
		interval := provider.BalanceProbe.IntervalDuration()
		if !p.due(key.ID, now) {
			continue
		}
		observation, err := ProbeBalance(ctx, p.client, provider, key)
		if err != nil {
			slog.Warn("quota: balance probe failed", "provider", provider.Name, "key_id", key.ID, "error", err)
			p.failed(key.ID, now, interval)
			continue
		}
		p.store.Observe(key.ID, observation)
		p.succeeded(key.ID, now, interval)
	}
}

func (p *Poller) due(keyID int64, now time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := p.schedule[keyID]
	if state == nil {
		state = &probeSchedule{nextAt: now}
		p.schedule[keyID] = state
	}
	return !now.Before(state.nextAt)
}

func (p *Poller) succeeded(keyID int64, now time.Time, interval time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.schedule[keyID] = &probeSchedule{nextAt: now.Add(interval)}
}

func (p *Poller) failed(keyID int64, now time.Time, interval time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	state := p.schedule[keyID]
	if state == nil {
		state = &probeSchedule{}
	}
	state.failures++
	delay := interval
	for i := 1; i < state.failures && delay < time.Hour; i++ {
		delay *= 2
	}
	if delay > time.Hour {
		delay = time.Hour
	}
	state.nextAt = now.Add(delay)
	p.schedule[keyID] = state
}

// Run probes immediately and then on every tick until ctx is cancelled.
func (p *Poller) Run(ctx context.Context, config func() ([]domain.Provider, []domain.ProviderKey)) {
	p.poll(ctx, config)

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.poll(ctx, config)
		}
	}
}

func (p *Poller) poll(ctx context.Context, config func() ([]domain.Provider, []domain.ProviderKey)) {
	providers, keys := config()
	p.PollOnce(ctx, providers, keys)
}
