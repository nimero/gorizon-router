package router

import (
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
)

func adaptiveServer(strategy domain.ComboStrategy, models []domain.Model) *Server {
	c := cache.New()
	c.Replace(cache.NewSnapshot(
		models,
		nil, nil, nil,
		[]domain.Combo{{
			ID:       1,
			Name:     "smart",
			Strategy: strategy,
			Targets: []domain.ComboTarget{
				{Model: models[0].ModelID},
				{Model: models[1].ModelID},
				{Model: models[2].ModelID},
			},
		}},
	))
	return &Server{
		cache:          c,
		comboWeight:    map[string][]int{},
		ttftEWMA:       map[int64]time.Duration{},
		completionEWMA: map[int64]float64{},
	}
}

func adaptiveModel(id, providerID int64, name string, input, output float64) domain.Model {
	return domain.Model{
		ID: id, ProviderID: providerID, ModelID: name,
		Modality: domain.ModalityChat, InputPrice: input, OutputPrice: output, Currency: "USD",
	}
}

func TestLeastLatencyUsesEWMAAndMedian(t *testing.T) {
	server := adaptiveServer(domain.ComboLeastLatency, []domain.Model{
		adaptiveModel(1, 1, "a", 1, 1),
		adaptiveModel(2, 2, "b", 1, 1),
		adaptiveModel(3, 3, "c", 1, 1),
	})
	server.ttftEWMA[1] = 100 * time.Millisecond
	server.ttftEWMA[2] = 300 * time.Millisecond

	attempts := server.attemptsFor("smart", nil)
	if attempts[0].ProviderID != 1 {
		t.Fatalf("first = %d, want the fastest provider", attempts[0].ProviderID)
	}
	if attempts[1].ProviderID != 3 {
		t.Errorf("second = %d, want the unseen provider at the 200ms median", attempts[1].ProviderID)
	}
	if attempts[2].ProviderID != 2 {
		t.Errorf("third = %d, want the slowest provider", attempts[2].ProviderID)
	}
}

func TestLeastLatencySkipsOpenBreakers(t *testing.T) {
	server := adaptiveServer(domain.ComboLeastLatency, []domain.Model{
		adaptiveModel(1, 1, "a", 1, 1),
		adaptiveModel(2, 2, "b", 1, 1),
		adaptiveModel(3, 3, "c", 1, 1),
	})
	server.ttftEWMA[1] = 10 * time.Millisecond
	server.ttftEWMA[2] = 200 * time.Millisecond
	server.ttftEWMA[3] = 300 * time.Millisecond
	server.breaker = breaker.New(breaker.DefaultConfig(), time.Now)
	for i := 0; i < 5; i++ {
		server.breaker.RecordFailure(1)
	}
	attempts := server.attemptsFor("smart", nil)
	if attempts[0].ProviderID != 2 {
		t.Errorf("first = %d, want the open provider skipped", attempts[0].ProviderID)
	}
	for _, model := range attempts {
		if model.ProviderID == 1 {
			t.Errorf("open provider is still in the attempt list: %+v", attempts)
		}
	}
}

func TestCheapestFirstUsesExpectedCost(t *testing.T) {
	server := adaptiveServer(domain.ComboCheapestFirst, []domain.Model{
		adaptiveModel(1, 1, "a", 10, 10),
		adaptiveModel(2, 2, "b", 1, 1),
		adaptiveModel(3, 3, "c", 2, 2),
	})
	raw := []byte(`{"model":"smart","max_tokens":100,"messages":[{"role":"user","content":"` +
		strings.Repeat("x", 1600) + `"}]}`)
	attempts := server.attemptsFor("smart", raw)
	if attempts[0].ProviderID != 2 || attempts[1].ProviderID != 3 || attempts[2].ProviderID != 1 {
		t.Errorf("order = %d,%d,%d, want 2,3,1", attempts[0].ProviderID, attempts[1].ProviderID, attempts[2].ProviderID)
	}
}

func TestRouteReasonExplainsTheChoice(t *testing.T) {
	server := adaptiveServer(domain.ComboCheapestFirst, []domain.Model{
		adaptiveModel(1, 1, "a", 10, 10),
		adaptiveModel(2, 2, "b", 1, 1),
		adaptiveModel(3, 3, "c", 2, 2),
	})
	reason := server.routeReason("smart", []byte(`{"model":"smart"}`), domain.Model{ID: 2, ProviderID: 2, ModelID: "b"})
	if reason == "" || !strings.Contains(reason, "strategy=cheapest_first") || !strings.Contains(reason, "est_cost=") {
		t.Errorf("reason = %q", reason)
	}

	server = adaptiveServer(domain.ComboLeastLatency, []domain.Model{
		adaptiveModel(1, 1, "a", 1, 1),
		adaptiveModel(2, 2, "b", 1, 1),
		adaptiveModel(3, 3, "c", 1, 1),
	})
	server.ttftEWMA[2] = 412 * time.Millisecond
	reason = server.routeReason("smart", nil, domain.Model{ID: 2, ProviderID: 2, ModelID: "b"})
	if !strings.Contains(reason, "strategy=least_latency") || !strings.Contains(reason, "ttft_ewma=412ms") {
		t.Errorf("latency reason = %q", reason)
	}
}
