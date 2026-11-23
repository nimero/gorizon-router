package router

import (
	"encoding/json"
	"sort"

	"gorizon-router/internal/domain"
)

// attemptsFor turns a requested public model name into ordered candidates.
// A combo name wins over a model with the same name.
func (s *Server) attemptsFor(model string, raw []byte) []domain.Model {
	if combo, ok := s.cache.Combo(model); ok {
		return s.comboAttempts(combo, raw)
	}
	return s.cache.FindModels(model)
}

func (s *Server) comboAttempts(combo domain.Combo, raw []byte) []domain.Model {
	switch combo.Strategy {
	case domain.ComboWeightedRoundRobin:
		return s.weightedAttempts(combo)
	case domain.ComboCheapestFirst:
		return s.cheapestAttempts(combo)
	case domain.ComboLeastLatency:
		return s.latencyAttempts(combo)
	case domain.ComboConditional:
		return s.conditionalAttempts(combo, raw)
	default:
		return s.orderedAttempts(combo, "")
	}
}

// conditionalAttempts moves the image or long-context target to the front.
// The token count is a 4-bytes-per-token estimate until a tokenizer lands.
func (s *Server) conditionalAttempts(combo domain.Combo, raw []byte) []domain.Model {
	first := ""
	if requestHasImage(raw) {
		first = combo.Config.ImageModel
	}
	if first == "" && combo.Config.ContextThreshold > 0 &&
		int64(len(raw))/4 > combo.Config.ContextThreshold {
		first = combo.Config.LongContextModel
	}
	return s.orderedAttempts(combo, first)
}

func (s *Server) orderedAttempts(combo domain.Combo, first string) []domain.Model {
	var out []domain.Model
	if first != "" {
		out = append(out, s.cache.FindModels(first)...)
	}
	for _, target := range combo.Targets {
		if target.Model != first {
			out = append(out, s.cache.FindModels(target.Model)...)
		}
	}
	return out
}

func requestHasImage(raw []byte) bool {
	if raw == nil {
		return false
	}
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false
	}
	return containsImage(payload)
}

func containsImage(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		if kind, ok := v["type"].(string); ok {
			if kind == "image_url" || kind == "input_image" || kind == "image" {
				return true
			}
		}
		for _, child := range v {
			if containsImage(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if containsImage(child) {
				return true
			}
		}
	}
	return false
}

func (s *Server) weightedAttempts(combo domain.Combo) []domain.Model {
	picked := s.pickWeighted(combo)
	return s.attemptsPicked(combo, picked)
}

// attemptsForPrice prices a cache hit without advancing any rotation state.
func (s *Server) attemptsForPrice(model string, raw []byte) []domain.Model {
	combo, ok := s.cache.Combo(model)
	if !ok {
		return s.cache.FindModels(model)
	}
	if combo.Strategy == domain.ComboWeightedRoundRobin {
		return s.attemptsPicked(combo, s.peekWeighted(combo))
	}
	return s.comboAttempts(combo, raw)
}

func (s *Server) attemptsPicked(combo domain.Combo, picked int) []domain.Model {
	out := append([]domain.Model{}, s.cache.FindModels(combo.Targets[picked].Model)...)
	for i, target := range combo.Targets {
		if i != picked {
			out = append(out, s.cache.FindModels(target.Model)...)
		}
	}
	return out
}

// peekWeighted returns the target a real request would pick next, without
// touching the stored scores.
func (s *Server) peekWeighted(combo domain.Combo) int {
	s.comboMu.Lock()
	weights := append([]int(nil), s.comboWeight[combo.Name]...)
	s.comboMu.Unlock()
	if len(weights) != len(combo.Targets) {
		weights = make([]int, len(combo.Targets))
	}
	picked, best := 0, 0
	for i, target := range combo.Targets {
		weight := target.Weight
		if weight <= 0 {
			weight = 1
		}
		score := weights[i] + weight
		if i == 0 || score > best {
			best, picked = score, i
		}
	}
	return picked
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
	out := s.orderedAttempts(combo, "")
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].InputPrice+out[i].OutputPrice < out[j].InputPrice+out[j].OutputPrice
	})
	return out
}

func (s *Server) latencyAttempts(combo domain.Combo) []domain.Model {
	out := s.orderedAttempts(combo, "")
	sort.SliceStable(out, func(i, j int) bool {
		return s.latencyOf(out[i].ProviderID) < s.latencyOf(out[j].ProviderID)
	})
	return out
}
