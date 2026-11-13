package cache_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
)

var (
	modelA = domain.Model{ID: 1, ProviderID: 1, ModelID: "deepseek-chat", Alias: "cheap-chat", Modality: domain.ModalityChat}
	modelB = domain.Model{ID: 2, ProviderID: 2, ModelID: "gpt-4o", Modality: domain.ModalityChat}
	modelC = domain.Model{ID: 3, ProviderID: 1, ModelID: "text-embed-3", Modality: domain.ModalityEmbedding}

	aclKey   = domain.ClientKey{ID: 1, Name: "app", KeyHash: "hash-acl", AllowedModels: []string{"cheap-chat"}}
	openKey  = domain.ClientKey{ID: 2, Name: "cli", KeyHash: "hash-open"}
	quotaKey = domain.ClientKey{ID: 3, Name: "web", KeyHash: "hash-quota", BudgetLimit: 10, BudgetUsed: 10}

	keyActive = domain.ProviderKey{ID: 1, ProviderID: 1, Name: "main", Status: domain.KeyActive}
	keyFrozen = domain.ProviderKey{ID: 2, ProviderID: 1, Name: "backup", Status: domain.KeyCooldown, CooldownUntil: time.Unix(5000, 0).UTC()}
	keySpent  = domain.ProviderKey{ID: 3, ProviderID: 2, Name: "dead", Status: domain.KeyExhausted}
)

func populated() *cache.Snapshot {
	return cache.NewSnapshot(
		[]domain.Model{modelA, modelB, modelC},
		[]domain.ClientKey{aclKey, openKey, quotaKey},
		[]domain.ProviderKey{keyActive, keyFrozen, keySpent},
		[]domain.Provider{
			{ID: 1, Name: "ds", Type: "openai", BaseURL: "https://ds"},
			{ID: 2, Name: "off", Type: "openai", BaseURL: "https://off"},
		},
		nil,
	)
}

func TestFindModelsAndCombo(t *testing.T) {
	combo := domain.Combo{ID: 1, Name: "smart", Strategy: domain.ComboFallback, Targets: []domain.ComboTarget{{Model: "cheap-chat", Weight: 1}}}
	c := cache.New()
	c.Replace(cache.NewSnapshot(
		[]domain.Model{modelA, modelB},
		nil, nil, nil,
		[]domain.Combo{combo},
	))

	found := c.FindModels("cheap-chat")
	if len(found) != 1 || found[0].ModelID != "deepseek-chat" {
		t.Fatalf("FindModels(cheap-chat) = %v, want the aliased model", found)
	}
	if got, ok := c.Combo("smart"); !ok || got.Name != "smart" {
		t.Errorf("Combo(smart) = %v, %v", got, ok)
	}
	if combos := c.ListCombos(); len(combos) != 1 || combos[0].Name != "smart" {
		t.Errorf("ListCombos = %v", combos)
	}
	if _, ok := c.Combo("missing"); ok {
		t.Error("missing combo found")
	}
}

func TestProviderLookupByID(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	p, ok := c.Provider(1)
	if !ok {
		t.Fatal("provider 1 not found")
	}
	if p.Name != "ds" || p.BaseURL != "https://ds" || p.ProxyPoolID != nil {
		t.Errorf("provider 1 = %+v", p)
	}
	if _, ok := c.Provider(9); ok {
		t.Error("unknown provider found, want miss")
	}
}

func TestListModelsSortedByPublicID(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	models := c.ListModels()
	if len(models) != 3 {
		t.Fatalf("len = %d, want 3", len(models))
	}
	if models[0].PublicID() != "cheap-chat" || models[1].PublicID() != "gpt-4o" || models[2].PublicID() != "text-embed-3" {
		t.Errorf("order = %q, %q, %q", models[0].PublicID(), models[1].PublicID(), models[2].PublicID())
	}
}

func TestClientKeyLookupByHash(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	if _, ok := c.ClientKey("hash-acl"); !ok {
		t.Error("hash-acl not found, want found")
	}
	if _, ok := c.ClientKey("no-such-hash"); ok {
		t.Error("unknown hash found, want miss")
	}
}

func TestModelsForClientFiltersByACL(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	models, ok := c.ModelsForClient("hash-acl")
	if !ok {
		t.Fatal("acl key not found")
	}
	if len(models) != 1 || models[0].PublicID() != "cheap-chat" {
		t.Errorf("acl key sees %v, want only cheap-chat", publicIDs(models))
	}

	models, ok = c.ModelsForClient("hash-open")
	if !ok {
		t.Fatal("open key not found")
	}
	if len(models) != 3 {
		t.Errorf("open key sees %d models, want all 3", len(models))
	}

	if models, ok := c.ModelsForClient("no-such-hash"); ok || models != nil {
		t.Errorf("unknown hash: ok=%v models=%v, want miss with nil models", ok, models)
	}
}

func TestProviderKeysGroupedByProvider(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	first := c.ProviderKeys(1)
	if len(first) != 2 {
		t.Fatalf("provider 1 keys = %d, want 2", len(first))
	}
	if first[0].ID != 1 || first[1].ID != 2 {
		t.Errorf("provider 1 key ids = %d, %d, want 1, 2", first[0].ID, first[1].ID)
	}

	second := c.ProviderKeys(2)
	if len(second) != 1 || second[0].Status != domain.KeyExhausted {
		t.Errorf("provider 2 keys = %v, want the exhausted key", second)
	}

	if got := c.ProviderKeys(99); got != nil {
		t.Errorf("unknown provider returned %v, want nil", got)
	}
}

func TestReplaceSwapsState(t *testing.T) {
	c := cache.New()

	if models := c.ListModels(); len(models) != 0 {
		t.Fatalf("fresh cache served %d models, want 0", len(models))
	}

	c.Replace(populated())
	if models := c.ListModels(); len(models) != 3 {
		t.Fatalf("after replace served %d models, want 3", len(models))
	}
}

// Readers run alongside Replace and must never see a torn state; -race checks it.
func TestConcurrentReadsDuringReplace(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	var wg sync.WaitGroup
	for reader := 0; reader < 4; reader++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				_ = c.ListModels()
				_, _ = c.ModelsForClient("hash-acl")
				_, _ = c.ClientKey("hash-open")
				_ = c.ProviderKeys(1)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 500; i++ {
			grown := domain.Model{ID: int64(100 + i), ProviderID: 9, ModelID: "m-" + strconv.Itoa(i), Modality: domain.ModalityChat}
			c.Replace(cache.NewSnapshot(append([]domain.Model{grown}, modelB), nil, nil, nil, nil))
		}
	}()
	wg.Wait()
}

func publicIDs(models []domain.Model) []string {
	ids := make([]string, len(models))
	for i, m := range models {
		ids[i] = m.PublicID()
	}
	return ids
}

func TestListProvidersAndProviderKeys(t *testing.T) {
	c := cache.New()
	c.Replace(populated())

	providers := c.ListProviders()
	if len(providers) != 2 || providers[0].ID != 1 || providers[1].ID != 2 {
		t.Errorf("providers = %+v", providers)
	}
	keys := c.ListProviderKeys()
	if len(keys) != 3 || keys[0].ID != 1 || keys[1].ID != 2 || keys[2].ID != 3 {
		t.Errorf("provider keys = %+v", keys)
	}
}
