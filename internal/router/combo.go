package router

import (
	"sort"

	"gorizon-router/internal/domain"
)

// attemptsFor turns a requested public model name into ordered candidates.
// A combo name wins over a model with the same name.
func (s *Server) attemptsFor(model string) []domain.Model {
	if combo, ok := s.cache.Combo(model); ok {
		return s.comboAttempts(combo)
	}
	return s.cache.FindModels(model)
}

func (s *Server) comboAttempts(combo domain.Combo) []domain.Model {
	switch combo.Strategy {
	case domain.ComboWeightedRoundRobin:
		return s.weightedAttempts(combo)
	case domain.ComboCheapestFirst:
		return s.cheapestAttempts(combo)
	case domain.ComboLeastLatency:
		return s.latencyAttempts(combo)
	default:
		// fallback and conditional share the configured order until
		// conditional routing gets its token estimate.
		return s.orderedAttempts(combo)
	}
}

func (s *Server) orderedAttempts(combo domain.Combo) []domain.Model {
	var out []domain.Model
	for _, target := range combo.Targets {
		out = append(out, s.cache.FindModels(target.Model)...)
	}
	return out
}

func (s *Server) weightedAttempts(combo domain.Combo) []domain.Model {
	picked := s.pickWeighted(combo)
	out := append([]domain.Model{}, s.cache.FindModels(combo.Targets[picked].Model)...)
	for i, target := range combo.Targets {
		if i != picked {
			out = append(out, s.cache.FindModels(target.Model)...)
		}
	}
	return out
}

// pickWeighted is smooth weighted round-robin over the combo targets.
func (s *Server) pickWeighted(combo domain.Combo) int {
	s.comboMu.Lock()
	defer s.comboMu.Unlock()

	weights := s.comboWeight[combo.Name]
	if len(weights) != len(combo.Targets) {
		weights = make([]int, len(combo.Targets))
	}

	total, picked, best := 0, 0, 0
	for i, target := range combo.Targets {
		weight := target.Weight
		if weight <= 0 {
			weight = 1
		}
		weights[i] += weight
		total += weight
		if weights[i] > best {
			best, picked = weights[i], i
		}
	}
	weights[picked] -= total
	s.comboWeight[combo.Name] = weights
	return picked
}

func (s *Server) cheapestAttempts(combo domain.Combo) []domain.Model {
	out := s.orderedAttempts(combo)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].InputPrice+out[i].OutputPrice < out[j].InputPrice+out[j].OutputPrice
	})
	return out
}

func (s *Server) latencyAttempts(combo domain.Combo) []domain.Model {
	out := s.orderedAttempts(combo)
	sort.SliceStable(out, func(i, j int) bool {
		return s.latencyOf(out[i].ProviderID) < s.latencyOf(out[j].ProviderID)
	})
	return out
}
