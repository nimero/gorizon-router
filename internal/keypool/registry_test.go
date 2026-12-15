package keypool_test

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
)

func provider(id int64, rotation domain.RotationStrategy) domain.Provider {
	return domain.Provider{
		ID:          id,
		Name:        fmt.Sprintf("p%d", id),
		Type:        "openai",
		BaseURL:     "https://example.invalid",
		KeyRotation: rotation,
	}
}

func registryFor(t *testing.T, clk *clock, providers []domain.Provider, keys []domain.ProviderKey) *keypool.Registry {
	t.Helper()
	reg := keypool.NewRegistry(clk.Now)
	reg.Sync(providers, keys)
	return reg
}

func acquireFrom(t *testing.T, reg *keypool.Registry, providerID int64) int64 {
	t.Helper()
	k, err := reg.Acquire(providerID)
	if err != nil {
		t.Fatalf("Acquire(%d): %v", providerID, err)
	}
	return k.ID
}

func TestRegistryKeepsProvidersApart(t *testing.T) {
	clk := newClock()
	reg := registryFor(t, clk,
		[]domain.Provider{provider(1, domain.RotationRoundRobin), provider(2, domain.RotationRoundRobin)},
		[]domain.ProviderKey{key(1, 10, 1), key(2, 20, 1)},
	)

	if got := acquireFrom(t, reg, 1); got != 10 {
		t.Errorf("provider 1 served key %d, want 10", got)
	}
	if got := acquireFrom(t, reg, 2); got != 20 {
		t.Errorf("provider 2 served key %d, want 20", got)
	}
	if _, err := reg.Acquire(9); !errors.Is(err, keypool.ErrUnknownProvider) {
		t.Errorf("err = %v, want ErrUnknownProvider", err)
	}
}

// A reload must not revive a key the upstream just rate-limited.
func TestSyncKeepsCooldownAcrossReload(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	keys := []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}
	reg := registryFor(t, clk, providers, keys)

	reg.Report(1, 1, http.StatusTooManyRequests, headers("Retry-After", "120"))
	reg.Sync(providers, keys)

	if got := acquireFrom(t, reg, 1); got != 2 {
		t.Fatalf("after reload served key %d, want 2: the limited key was revived", got)
	}
	clk.Advance(120 * time.Second)
	if got := acquireFrom(t, reg, 1); got != 1 {
		t.Errorf("after the window served key %d, want the primary back", got)
	}
}

func TestSyncDoesNotReviveAKilledKey(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	keys := []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)}
	reg := registryFor(t, clk, providers, keys)

	reg.Report(1, 1, http.StatusUnauthorized, nil)
	reg.Sync(providers, keys)
	clk.Advance(365 * 24 * time.Hour)

	if got := acquireFrom(t, reg, 1); got != 2 {
		t.Errorf("served key %d after the kill and reload, want 2", got)
	}
}

func TestSyncRevivesAReplacedSecret(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	keys := []domain.ProviderKey{key(1, 1, 1)}
	reg := registryFor(t, clk, providers, keys)
	reg.Report(1, 1, http.StatusUnauthorized, nil)

	reg.Sync(providers, keys)
	if _, err := reg.Acquire(1); !errors.Is(err, keypool.ErrNoKeyAvailable) {
		t.Fatalf("same-secret reload err = %v, want the kill kept", err)
	}

	replaced := key(1, 1, 1)
	replaced.APIKey = domain.Secret("sk-replaced")
	reg.Sync(providers, []domain.ProviderKey{replaced})
	if got := acquireFrom(t, reg, 1); got != 1 {
		t.Errorf("served key %d, want the key with the replaced secret", got)
	}
}

func TestSyncKeepsLastUsed(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	keys := []domain.ProviderKey{key(1, 1, 1)}
	reg := registryFor(t, clk, providers, keys)
	acquireFrom(t, reg, 1)

	reg.Sync(providers, keys)
	snaps := reg.Snapshots()
	if len(snaps) != 1 || !snaps[0].LastUsedAt.Equal(clk.Now()) {
		t.Fatalf("last used after reload = %v, want %v", snaps[0].LastUsedAt, clk.Now())
	}
}

// An admin disable is a config change, so it wins; re-enabling it in config
// brings the key back even though the runtime had it disabled.
func TestSyncAppliesAdminDisableAndReenable(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	reg := registryFor(t, clk, providers, []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)})

	disabled := key(1, 1, 1)
	disabled.Status = domain.KeyDisabled
	reg.Sync(providers, []domain.ProviderKey{disabled, key(1, 2, 1)})
	if got := acquireFrom(t, reg, 1); got != 2 {
		t.Fatalf("while disabled served key %d, want 2", got)
	}

	reg.Sync(providers, []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)})
	if got := acquireFrom(t, reg, 1); got != 1 {
		t.Errorf("after re-enable served key %d, want the primary 1 back", got)
	}
}

func TestSyncDropsKeysRemovedFromConfig(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationFailover)}
	reg := registryFor(t, clk, providers, []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1)})

	reg.Sync(providers, []domain.ProviderKey{key(1, 2, 1)})
	for i := 0; i < 2; i++ {
		if got := acquireFrom(t, reg, 1); got != 2 {
			t.Errorf("served key %d, want only key 2 after the removal", got)
		}
	}
}

// Requests, upstream reports and config reloads run together; -race checks
// that the registry and every pool guard their state.
func TestRegistryAcquireReportAndSyncAreRaceFree(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationRoundRobin)}
	keys := []domain.ProviderKey{key(1, 1, 1), key(1, 2, 1), key(1, 3, 1)}
	reg := registryFor(t, clk, providers, keys)

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				k, err := reg.Acquire(1)
				if err != nil {
					if !errors.Is(err, keypool.ErrNoKeyAvailable) {
						t.Errorf("Acquire: %v", err)
					}
					continue
				}
				if i%3 == 0 {
					reg.Report(1, k.ID, http.StatusTooManyRequests, headers("Retry-After", "1"))
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 50; i++ {
			reg.Sync(providers, keys)
			clk.Advance(time.Second)
		}
	}()
	wg.Wait()
}

func TestNoteKeepsTheLastResultAcrossAReload(t *testing.T) {
	clk := newClock()
	providers := []domain.Provider{provider(1, domain.RotationRoundRobin)}
	keys := []domain.ProviderKey{key(1, 10, 1)}
	reg := registryFor(t, clk, providers, keys)

	reg.Note(1, 10, "502")
	reg.Sync(providers, keys)
	got, ok := reg.State(1, 10)
	if !ok || got.LastResult != "502" || got.LastResultAt.IsZero() {
		t.Fatalf("state = %+v, %v, want the 502 to survive a reload", got, ok)
	}
}
