package cache_test

import (
	"fmt"
	"strconv"
	"testing"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
)

// benchSnapshot imitates a healthy mid-size deployment: 500 models across
// 5 providers and 200 client keys.
func benchSnapshot() *cache.Snapshot {
	models := make([]domain.Model, 500)
	for i := range models {
		models[i] = domain.Model{
			ID:         int64(i),
			ProviderID: int64(i%5 + 1),
			ModelID:    "model-" + strconv.Itoa(i),
			Modality:   domain.ModalityChat,
		}
	}
	keys := make([]domain.ClientKey, 200)
	for i := range keys {
		keys[i] = domain.ClientKey{
			ID:            int64(i),
			Name:          fmt.Sprintf("key-%d", i),
			KeyHash:       fmt.Sprintf("hash-%d", i),
			AllowedModels: []string{"model-1", "model-2"},
		}
	}
	return cache.NewSnapshot(models, keys, nil, nil, nil)
}

func BenchmarkListModels(b *testing.B) {
	c := cache.New()
	c.Replace(benchSnapshot())
	b.ReportAllocs()
	for b.Loop() {
		_ = c.ListModels()
	}
}

func BenchmarkModelsForClient(b *testing.B) {
	c := cache.New()
	c.Replace(benchSnapshot())
	b.ReportAllocs()
	for b.Loop() {
		_, _ = c.ModelsForClient("hash-1")
	}
}

func BenchmarkClientKeyLookup(b *testing.B) {
	c := cache.New()
	c.Replace(benchSnapshot())
	b.ReportAllocs()
	for b.Loop() {
		_, _ = c.ClientKey("hash-1")
	}
}
