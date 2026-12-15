// Package cache is the hot path: /v1/models and key validation never touch
// SQLite. State is an immutable Snapshot behind an atomic pointer.
package cache

import (
	"slices"
	"strings"
	"sync/atomic"
	"unicode"

	"gorizon-router/internal/domain"
)

// Snapshot is an immutable view of the hot state. Construct one with
// NewSnapshot and publish it with Cache.Replace.
type Snapshot struct {
	models []domain.Model

	modelsByPublicID map[string][]domain.Model
	clientKeys       map[string]domain.ClientKey    // by sha256 hash
	providerKeys     map[int64][]domain.ProviderKey // by provider id
	providers        map[int64]domain.Provider      // by provider id
	combosByName     map[string]domain.Combo
	combos           []domain.Combo
}

// NewSnapshot builds a snapshot from flat slices. Inputs are copied, so
// later mutations by the caller cannot corrupt the published state.
func NewSnapshot(models []domain.Model, clientKeys []domain.ClientKey, providerKeys []domain.ProviderKey, providers []domain.Provider, combos []domain.Combo) *Snapshot {
	s := &Snapshot{
		models:           slices.Clone(models),
		modelsByPublicID: make(map[string][]domain.Model),
		clientKeys:       make(map[string]domain.ClientKey, len(clientKeys)),
		providerKeys:     make(map[int64][]domain.ProviderKey),
		providers:        make(map[int64]domain.Provider, len(providers)),
		combosByName:     make(map[string]domain.Combo, len(combos)),
		combos:           slices.Clone(combos),
	}
	for _, key := range clientKeys {
		s.clientKeys[key.KeyHash] = key
	}
	for _, key := range providerKeys {
		s.providerKeys[key.ProviderID] = append(s.providerKeys[key.ProviderID], key)
	}
	for _, p := range providers {
		s.providers[p.ID] = p
	}
	slices.SortFunc(s.models, func(a, b domain.Model) int {
		if c := compareStrings(a.PublicID(), b.PublicID()); c != 0 {
			return c
		}
		if c := compareInt64(int64(s.providers[a.ProviderID].Priority), int64(s.providers[b.ProviderID].Priority)); c != 0 {
			return c
		}
		if c := compareInt64(a.ProviderID, b.ProviderID); c != 0 {
			return c
		}
		return compareInt64(a.ID, b.ID)
	})
	for _, m := range s.models {
		s.modelsByPublicID[m.PublicID()] = append(s.modelsByPublicID[m.PublicID()], m)
	}
	for _, combo := range s.combos {
		s.combosByName[combo.Name] = combo
	}
	slices.SortFunc(s.combos, func(a, b domain.Combo) int { return compareStrings(a.Name, b.Name) })
	return s
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func compareInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// Cache publishes snapshots. Replace is the only write; every read is a
// pointer load, so the hot path never blocks and never allocates a lock.
type Cache struct {
	snap atomic.Pointer[Snapshot]
}

// New returns a cache serving an empty snapshot.
func New() *Cache {
	c := &Cache{}
	c.Replace(NewSnapshot(nil, nil, nil, nil, nil))
	return c
}

// Replace atomically publishes a snapshot. Expect a single publisher.
func (c *Cache) Replace(s *Snapshot) {
	c.snap.Store(s)
}

// ListModels returns every enabled model, sorted by public ID so handlers
// emit a stable list without sorting per request.
func (c *Cache) ListModels() []domain.Model {
	return c.snap.Load().models
}

// ClientKey resolves a client key by the sha256 hash of the presented
// sk-grzn-... key.
func (c *Cache) ClientKey(keyHash string) (domain.ClientKey, bool) {
	key, ok := c.snap.Load().clientKeys[keyHash]
	return key, ok
}

// ModelsForClient returns the models a key may call by its SHA-256 hash; an
// unknown hash yields ok=false, which the handler reports as a 401.
func (c *Cache) ModelsForClient(keyHash string) ([]domain.Model, bool) {
	key, ok := c.ClientKey(keyHash)
	if !ok {
		return nil, false
	}
	var models []domain.Model
	for _, m := range c.ListModels() {
		if key.AllowsModel(m.PublicID()) {
			models = append(models, m)
		}
	}
	return models, true
}

// ProviderKeys returns the upstream keys of one provider, snapshot order.
func (c *Cache) ProviderKeys(providerID int64) []domain.ProviderKey {
	return c.snap.Load().providerKeys[providerID]
}

// Provider returns one enabled provider by ID.
func (c *Cache) Provider(id int64) (domain.Provider, bool) {
	p, ok := c.snap.Load().providers[id]
	return p, ok
}

// FindModels returns every enabled model row served under a public ID,
// deterministic by provider order taken from the sorted snapshot.
func (c *Cache) FindModels(publicID string) []domain.Model {
	return c.snap.Load().modelsByPublicID[publicID]
}

func ProviderSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// FindPinned resolves "provider/model": the text before the first slash names
// a provider (by name or slug, any case) and the rest is a model public ID on
// that provider. It returns that provider's models and the bare public ID.
func (c *Cache) FindPinned(address string) ([]domain.Model, string, bool) {
	prefix, rest, found := strings.Cut(address, "/")
	if !found || prefix == "" || rest == "" {
		return nil, "", false
	}
	snap := c.snap.Load()
	for _, model := range snap.modelsByPublicID[rest] {
		provider, ok := snap.providers[model.ProviderID]
		if !ok {
			continue
		}
		if strings.EqualFold(provider.Name, prefix) || ProviderSlug(provider.Name) == strings.ToLower(prefix) {
			return []domain.Model{model}, rest, true
		}
	}
	return nil, "", false
}

func (c *Cache) Combo(name string) (domain.Combo, bool) {
	combo, ok := c.snap.Load().combosByName[name]
	return combo, ok
}

// ListCombos returns all combos sorted by name.
func (c *Cache) ListCombos() []domain.Combo {
	return c.snap.Load().combos
}

// ListProviders returns every enabled provider sorted by id.
func (c *Cache) ListProviders() []domain.Provider {
	snap := c.snap.Load()
	providers := make([]domain.Provider, 0, len(snap.providers))
	for _, provider := range snap.providers {
		providers = append(providers, provider)
	}
	slices.SortFunc(providers, func(a, b domain.Provider) int { return compareInt64(a.ID, b.ID) })
	return providers
}

// ListProviderKeys returns every configured provider key sorted by provider
// and key id. The quota poller uses it without touching SQLite.
func (c *Cache) ListProviderKeys() []domain.ProviderKey {
	snap := c.snap.Load()
	var keys []domain.ProviderKey
	for _, providerKeys := range snap.providerKeys {
		keys = append(keys, providerKeys...)
	}
	slices.SortFunc(keys, func(a, b domain.ProviderKey) int {
		if a.ProviderID != b.ProviderID {
			return compareInt64(a.ProviderID, b.ProviderID)
		}
		return compareInt64(a.ID, b.ID)
	})
	return keys
}
