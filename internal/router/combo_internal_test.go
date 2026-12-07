package router

import (
	"sync"
	"testing"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
)

func weightedServer() *Server {
	c := cache.New()
	c.Replace(cache.NewSnapshot(
		[]domain.Model{
			{ID: 1, ProviderID: 1, ModelID: "a"},
			{ID: 2, ProviderID: 2, ModelID: "b"},
		},
		nil, nil, nil,
		[]domain.Combo{{
			ID: 1, Name: "smart", Strategy: domain.ComboWeightedRoundRobin,
			Targets: []domain.ComboTarget{{Model: "a", Weight: 1}, {Model: "b", Weight: 1}},
		}},
	))
	return &Server{cache: c, comboWeight: map[string][]int{}}
}

func TestWeightedPeekDoesNotRaceThePicker(t *testing.T) {
	server := weightedServer()
	combo, ok := server.cache.Combo("smart")
	if !ok {
		t.Fatal("combo missing")
	}

	var wg sync.WaitGroup
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				server.pickWeighted(combo)
			}
		}()
	}
	for worker := 0; worker < 4; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 1000; i++ {
				server.peekWeighted(combo)
				server.attemptsForPrice("smart", nil)
			}
		}()
	}
	wg.Wait()
}

func TestPricingDoesNotAdvanceWeightedRoundRobin(t *testing.T) {
	plain := weightedServer()
	priced := weightedServer()

	first := plain.attemptsFor("smart", nil)[0].ModelID
	if got := priced.attemptsFor("smart", nil)[0].ModelID; got != first {
		t.Fatalf("first pick differs: %s vs %s", first, got)
	}
	for i := 0; i < 5; i++ {
		priced.attemptsForPrice("smart", nil)
	}
	if got, want := priced.attemptsFor("smart", nil)[0].ModelID, plain.attemptsFor("smart", nil)[0].ModelID; got != want {
		t.Errorf("next pick after pricing = %s, want %s", got, want)
	}
}

func TestComboTargetPinnedToProvider(t *testing.T) {
	c := cache.New()
	c.Replace(cache.NewSnapshot(
		[]domain.Model{
			{ID: 1, ProviderID: 1, ModelID: "first"},
			{ID: 2, ProviderID: 2, ModelID: "shared"},
			{ID: 3, ProviderID: 3, ModelID: "shared"},
		},
		nil, nil, nil,
		[]domain.Combo{{
			ID: 1, Name: "pinned", Strategy: domain.ComboFallback,
			Targets: []domain.ComboTarget{
				{Model: "first", Weight: 1},
				{Model: "shared", ProviderID: 3, Weight: 1},
				{Model: "shared", ProviderID: 2, Weight: 1},
			},
		}},
	))
	server := &Server{cache: c, comboWeight: map[string][]int{}}

	attempts := server.attemptsFor("pinned", nil)
	got := make([]int64, 0, len(attempts))
	for _, model := range attempts {
		got = append(got, model.ID)
	}
	want := []int64{1, 3, 2}
	if len(got) != len(want) {
		t.Fatalf("attempts = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("attempts = %v, want %v", got, want)
		}
	}
}
