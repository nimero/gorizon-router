package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/domain"
)

// attemptsFor turns a requested public model name into ordered candidates.
// A combo name wins over a model with the same name.
func (s *Server) attemptsFor(model string, raw []byte) []domain.Model {
	if combo, ok := s.cache.Combo(model); ok {
		return s.comboAttempts(combo, raw)
	}
	return s.findModels(model)
}

// findModels answers a plain public ID first, so a model whose own name
// contains a slash keeps working, and only then reads the name as
// "provider/model".
func (s *Server) findModels(name string) []domain.Model {
	if models := s.cache.FindModels(name); len(models) > 0 {
		return models
	}
	pinned, _, _ := s.cache.FindPinned(name)
	return pinned
}

// allowsModel lets a client key call "provider/model" when it may call the
// bare model or the full address.
func (s *Server) allowsModel(key domain.ClientKey, name string) bool {
	if key.AllowsModel(name) {
		return true
	}
	if len(s.cache.FindModels(name)) > 0 {
		return false
	}
	_, bare, ok := s.cache.FindPinned(name)
	return ok && key.AllowsModel(bare)
}

func (s *Server) comboAttempts(combo domain.Combo, raw []byte) []domain.Model {
	switch combo.Strategy {
	case domain.ComboWeightedRoundRobin:
		return s.weightedAttempts(combo)
	case domain.ComboCheapestFirst:
		return s.cheapestAttempts(combo, raw)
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
		for _, target := range combo.Targets {
			if target.Model == first {
				out = append(out, s.targetModels(combo, target)...)
			}
		}
	}
	for _, target := range combo.Targets {
		if first == "" || target.Model != first {
			out = append(out, s.targetModels(combo, target)...)
		}
	}
	return out
}

// targetModels copies the matching models and stamps them with the step's
// failover limits, falling back to the combo's own.
func (s *Server) targetModels(combo domain.Combo, target domain.ComboTarget) []domain.Model {
	timeout := target.TimeoutSeconds
	if timeout == 0 {
		timeout = combo.Config.FirstByteSeconds
	}
	retries := target.Retries
	if retries == 0 {
		retries = combo.Config.Retries
	}
	models := s.cache.FindModels(target.Model)
	out := make([]domain.Model, 0, len(models))
	for _, model := range models {
		if target.ProviderID != 0 && model.ProviderID != target.ProviderID {
			continue
		}
		model.FirstByte = time.Duration(timeout) * time.Second
		model.Retries = retries
		out = append(out, model)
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
		return s.findModels(model)
	}
	if combo.Strategy == domain.ComboWeightedRoundRobin {
		return s.attemptsPicked(combo, s.peekWeighted(combo))
	}
	return s.comboAttempts(combo, raw)
}

func (s *Server) attemptsPicked(combo domain.Combo, picked int) []domain.Model {
	out := append([]domain.Model{}, s.targetModels(combo, combo.Targets[picked])...)
	for i, target := range combo.Targets {
		if i != picked {
			out = append(out, s.targetModels(combo, target)...)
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

func (s *Server) cheapestAttempts(combo domain.Combo, raw []byte) []domain.Model {
	out := s.filterOpen(s.orderedAttempts(combo, ""))
	estPrompt := float64(len(raw)) / 4
	sort.SliceStable(out, func(i, j int) bool {
		left := s.estimatedCost(out[i], estPrompt, s.estimatedCompletion(raw, out[i].ID))
		right := s.estimatedCost(out[j], estPrompt, s.estimatedCompletion(raw, out[j].ID))
		if left != right {
			return left < right
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (s *Server) latencyAttempts(combo domain.Combo) []domain.Model {
	out := s.filterOpen(s.orderedAttempts(combo, ""))
	sort.SliceStable(out, func(i, j int) bool {
		left := s.ttftOf(out[i].ProviderID)
		right := s.ttftOf(out[j].ProviderID)
		if left != right {
			return left < right
		}
		return out[i].ProviderID < out[j].ProviderID
	})
	return out
}

// filterOpen drops targets whose provider breaker is open. A half-open probe
// is still allowed through the normal dispatch path.
func (s *Server) filterOpen(models []domain.Model) []domain.Model {
	if s.breaker == nil {
		return models
	}
	out := make([]domain.Model, 0, len(models))
	for _, model := range models {
		snapshot := s.breaker.Snapshot(model.ProviderID)
		if snapshot.State == breaker.StateOpen {
			continue
		}
		out = append(out, model)
	}
	return out
}

func (s *Server) estimatedCompletion(raw []byte, modelID int64) float64 {
	if tokens := maxTokensFromRaw(raw); tokens > 0 {
		return float64(tokens)
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if value, ok := s.completionEWMA[modelID]; ok {
		return value
	}
	return 512
}

func maxTokensFromRaw(raw []byte) int64 {
	if len(raw) == 0 {
		return 0
	}
	var payload map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return 0
	}
	for _, key := range []string{"max_tokens", "max_completion_tokens", "max_output_tokens"} {
		if value, ok := payload[key].(json.Number); ok {
			if tokens, err := value.Int64(); err == nil && tokens > 0 {
				return tokens
			}
		}
	}
	return 0
}

func (s *Server) estimatedCost(model domain.Model, prompt, completion float64) float64 {
	amount := prompt*model.InputPrice/1e6 + completion*model.OutputPrice/1e6
	s.moneyMu.RLock()
	money := s.money
	s.moneyMu.RUnlock()
	if money == nil {
		return amount
	}
	return money.Convert(amount, model.Currency)
}

func (s *Server) recordTTFT(providerID int64, observed time.Duration) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if old, ok := s.ttftEWMA[providerID]; ok {
		s.ttftEWMA[providerID] = time.Duration(float64(old)*0.8 + float64(observed)*0.2)
		return
	}
	s.ttftEWMA[providerID] = observed
}

func (s *Server) ttftOf(providerID int64) time.Duration {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if value, ok := s.ttftEWMA[providerID]; ok {
		return value
	}
	values := make([]time.Duration, 0, len(s.ttftEWMA))
	for _, value := range s.ttftEWMA {
		values = append(values, value)
	}
	if len(values) == 0 {
		return 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return (values[middle-1] + values[middle]) / 2
}

func (s *Server) recordCompletion(modelID, completion int64) {
	if completion <= 0 {
		return
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if old, ok := s.completionEWMA[modelID]; ok {
		s.completionEWMA[modelID] = old*0.8 + float64(completion)*0.2
		return
	}
	s.completionEWMA[modelID] = float64(completion)
}

// routeReason explains a combo choice for request logs and the live tail.
func (s *Server) routeReason(requested string, raw []byte, chosen domain.Model) string {
	combo, ok := s.cache.Combo(requested)
	if !ok {
		return ""
	}
	switch combo.Strategy {
	case domain.ComboLeastLatency:
		return fmt.Sprintf("strategy=least_latency ttft_ewma=%s", s.ttftOf(chosen.ProviderID))
	case domain.ComboCheapestFirst:
		prompt := float64(len(raw)) / 4
		cost := s.estimatedCost(chosen, prompt, s.estimatedCompletion(raw, chosen.ID))
		return fmt.Sprintf("strategy=cheapest_first est_cost=%.6f", cost)
	case domain.ComboWeightedRoundRobin:
		return "strategy=weighted_round_robin target=" + chosen.PublicID()
	case domain.ComboConditional:
		return "strategy=conditional target=" + chosen.PublicID()
	default:
		return "strategy=fallback target=" + chosen.PublicID()
	}
}
