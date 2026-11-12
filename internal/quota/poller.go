package quota

import (
	"context"
	"log/slog"
	"time"

	"gorizon-router/internal/domain"
)

// DefaultPollInterval is how often account balances are refreshed.
const DefaultPollInterval = 5 * time.Minute

// Poller refreshes balances for provider types that have a Probe.
type Poller struct {
	store    *Registry
	probes   map[string]Probe // by provider type
	interval time.Duration
}

// NewPoller returns a poller. A non-positive interval falls back to
// DefaultPollInterval.
func NewPoller(store *Registry, probes map[string]Probe, interval time.Duration) *Poller {
	if interval <= 0 {
		interval = DefaultPollInterval
	}
	return &Poller{store: store, probes: probes, interval: interval}
}

// PollOnce asks every supported key's endpoint once. Failures are logged and
// skipped: one broken provider must not stop the others.
func (p *Poller) PollOnce(ctx context.Context, providers []domain.Provider, keys []domain.ProviderKey) {
	byID := make(map[int64]domain.Provider, len(providers))
	for _, provider := range providers {
		byID[provider.ID] = provider
	}
	for _, key := range keys {
		provider, ok := byID[key.ProviderID]
		if !ok {
			continue
		}
		probe := p.probes[provider.Type]
		if probe == nil {
			continue
		}
		obs, err := probe.Probe(ctx, provider, key)
		if err != nil {
			slog.Warn("quota: probe failed", "provider", provider.Name, "key_id", key.ID, "error", err)
			continue
		}
		p.store.Observe(key.ID, obs)
	}
}

// Run polls immediately and then every interval until ctx is cancelled.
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
