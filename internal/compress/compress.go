// Package compress shrinks chat prompts before they go upstream: tool output
// truncation and a sliding window that keeps system prompts and recent turns.
package compress

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"gorizon-router/internal/domain"
)

const (
	defaultKeepLast = 6
	truncatedMarker = "\n...[truncated]...\n"
)

// Apply transforms an OpenAI-style chat body. A body without messages, or a
// disabled config, is returned byte-identical.
func Apply(body []byte, cfg domain.CompressionConfig) ([]byte, error) {
	if !cfg.Enabled() {
		return body, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("compress: parse body: %w", err)
	}
	messages, ok := payload["messages"].([]any)
	if !ok || len(messages) == 0 {
		return body, nil
	}

	changed := false
	if cfg.ToolChars > 0 {
		changed = truncateToolOutputs(messages, cfg.ToolChars) || changed
	}
	if cfg.MaxTokens > 0 {
		changed = applyWindow(payload, messages, cfg) || changed
	}
	if !changed {
		return body, nil
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("compress: marshal body: %w", err)
	}
	return out, nil
}

func truncateToolOutputs(messages []any, limit int) bool {
	changed := false
	for _, raw := range messages {
		message, ok := raw.(map[string]any)
		if !ok || message["role"] != "tool" {
			continue
		}
		content, ok := message["content"].(string)
		if !ok || len(content) <= limit {
			continue
		}
		head := limit * 7 / 10
		tail := limit - head
		message["content"] = cutHead(content, head) + truncatedMarker + cutTail(content, tail)
		changed = true
	}
	return changed
}

// cutHead keeps at most n bytes without splitting a UTF-8 rune.
func cutHead(value string, n int) string {
	if n >= len(value) {
		return value
	}
	for n > 0 && !utf8.RuneStart(value[n]) {
		n--
	}
	return value[:n]
}

// cutTail drops bytes from the front without splitting a UTF-8 rune.
func cutTail(value string, n int) string {
	start := len(value) - n
	if start <= 0 {
		return value
	}
	for start < len(value) && !utf8.RuneStart(value[start]) {
		start++
	}
	return value[start:]
}

// applyWindow drops the oldest non-system messages until the estimated token
// count fits, always keeping the last KeepLast messages and every system
// prompt. Tokens are estimated at 4 bytes each until a tokenizer lands.
func applyWindow(payload map[string]any, messages []any, cfg domain.CompressionConfig) bool {
	keepLast := cfg.KeepLast
	if keepLast <= 0 {
		keepLast = defaultKeepLast
	}

	system := make([]any, 0, 2)
	conversation := make([]any, 0, len(messages))
	for _, message := range messages {
		if m, ok := message.(map[string]any); ok && m["role"] == "system" {
			system = append(system, message)
			continue
		}
		conversation = append(conversation, message)
	}

	if len(conversation) <= keepLast {
		return false
	}

	// Size the body once, then subtract each dropped message; re-marshaling
	// the full payload per iteration is quadratic.
	all := append(append([]any{}, system...), conversation...)
	probe := make(map[string]any, len(payload))
	for key, value := range payload {
		probe[key] = value
	}
	probe["messages"] = all
	encoded, err := json.Marshal(probe)
	if err != nil {
		return false
	}
	total := len(encoded)

	dropped := false
	groups := groupMessages(conversation)
	for len(conversation) > keepLast && total/4 > cfg.MaxTokens {
		group := groups[0]
		// A tool-call turn and its results are one unit: drop all of it or
		// none, so the window never leaves an orphan tool message.
		if len(conversation)-len(group) < keepLast {
			break
		}
		for _, message := range group {
			size, err := json.Marshal(message)
			if err != nil {
				return false
			}
			total -= len(size) + 1
		}
		conversation = conversation[len(group):]
		groups = groups[1:]
		dropped = true
	}
	if !dropped {
		return false
	}
	payload["messages"] = append(system, conversation...)
	return true
}

// groupMessages pairs every assistant tool-call turn with the tool results
// that answer it. A stray tool message forms its own group.
func groupMessages(conversation []any) [][]any {
	groups := make([][]any, 0, len(conversation))
	for i := 0; i < len(conversation); {
		end := i + 1
		if hasToolCalls(conversation[i]) || roleOf(conversation[i]) == "tool" {
			for end < len(conversation) && roleOf(conversation[end]) == "tool" {
				end++
			}
		}
		groups = append(groups, conversation[i:end])
		i = end
	}
	return groups
}

func hasToolCalls(message any) bool {
	m, ok := message.(map[string]any)
	if !ok {
		return false
	}
	calls, ok := m["tool_calls"].([]any)
	return ok && len(calls) > 0
}

func roleOf(message any) string {
	m, ok := message.(map[string]any)
	if !ok {
		return ""
	}
	role, _ := m["role"].(string)
	return role
}
