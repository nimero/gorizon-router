// Package compress shrinks chat prompts before they go upstream: tool output
// truncation and a sliding window that keeps system prompts and recent turns.
package compress

import (
	"encoding/json"
	"fmt"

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
		message["content"] = content[:head] + truncatedMarker + content[len(content)-tail:]
		changed = true
	}
	return changed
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

	dropped := false
	for len(conversation) > keepLast && estimate(payload) > cfg.MaxTokens {
		conversation = conversation[1:]
		dropped = true
	}
	if !dropped {
		return false
	}
	payload["messages"] = append(system, conversation...)
	return true
}

func estimate(payload map[string]any) int {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return 0
	}
	return len(encoded) / 4
}
