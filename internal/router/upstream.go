package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gorizon-router/internal/domain"
)

// withUpstreamModel names the chosen target's upstream model in a JSON body.
// Clients address combos and aliases by their public name, which providers
// do not know. A body that already names the upstream model passes through
// byte-identical.
func withUpstreamModel(body io.ReadSeeker, shape requestShape, upstreamID string) (io.ReadSeeker, requestShape, error) {
	if shape.Raw == nil || upstreamID == "" || shape.Model == upstreamID {
		return body, shape, nil
	}
	payload, err := decodeJSONObject(shape.Raw)
	if err != nil {
		return nil, shape, fmt.Errorf("router: parse body for upstream model: %w", err)
	}
	payload["model"] = upstreamID
	mutated, err := json.Marshal(payload)
	if err != nil {
		return nil, shape, fmt.Errorf("router: encode body with upstream model: %w", err)
	}
	shape.Model = upstreamID
	shape.Raw = mutated
	shape.Size = int64(len(mutated))
	return bytes.NewReader(mutated), shape, nil
}

// applyUpstreamPolicy rewrites a JSON body with a model's aggregator policy.
// A request without a policy passes through byte-identical.
func applyUpstreamPolicy(body io.ReadSeeker, shape requestShape, cfg domain.UpstreamConfig) (io.ReadSeeker, requestShape, error) {
	if cfg.Empty() || shape.Raw == nil {
		return body, shape, nil
	}
	payload, err := decodeJSONObject(shape.Raw)
	if err != nil {
		return nil, shape, fmt.Errorf("router: parse body for upstream policy: %w", err)
	}

	if object := cfg.ProviderObject(); len(object) > 0 {
		if existing, ok := payload["provider"].(map[string]any); ok {
			for key, value := range object {
				existing[key] = value
			}
			payload["provider"] = existing
		} else {
			payload["provider"] = object
		}
	}
	for key, value := range cfg.ExtraBody {
		payload[key] = value
	}

	mutated, err := json.Marshal(payload)
	if err != nil {
		return nil, shape, fmt.Errorf("router: encode body with upstream policy: %w", err)
	}
	shape.Raw = mutated
	shape.Size = int64(len(mutated))
	return bytes.NewReader(mutated), shape, nil
}

// applyProviderCompat applies a provider's compatibility profile after the
// model policy, so strips and renames also affect fields added by that policy.
func applyProviderCompat(body io.ReadSeeker, shape requestShape, cfg domain.CompatConfig) (io.ReadSeeker, requestShape, error) {
	if cfg.BodyEmpty() || shape.Raw == nil {
		return body, shape, nil
	}
	payload, err := decodeJSONObject(shape.Raw)
	if err != nil {
		return nil, shape, fmt.Errorf("router: parse body for provider compatibility: %w", err)
	}
	applyCompatBody(payload, cfg)
	mutated, err := json.Marshal(payload)
	if err != nil {
		return nil, shape, fmt.Errorf("router: encode body with provider compatibility: %w", err)
	}
	shape.Raw = mutated
	shape.Size = int64(len(mutated))
	return bytes.NewReader(mutated), shape, nil
}

func decodeJSONObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return nil, err
	}
	if payload == nil {
		return nil, fmt.Errorf("request body must be a JSON object")
	}
	return payload, nil
}

func applyCompatBody(payload map[string]any, cfg domain.CompatConfig) {
	for _, field := range cfg.StripFields {
		delete(payload, field)
	}
	for old, next := range cfg.RenameFields {
		if value, ok := payload[old]; ok {
			payload[next] = value
			delete(payload, old)
		}
	}

	messages, ok := payload["messages"].([]any)
	if !ok {
		return
	}
	for _, item := range messages {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if role, ok := message["role"].(string); ok {
			if mapped, found := cfg.RoleMapping[role]; found {
				message["role"] = mapped
			}
		}
	}
	if cfg.MergeConsecutiveRoles {
		messages = mergeConsecutiveMessages(messages)
	}
	if cfg.StripEmptyToolContent {
		for _, item := range messages {
			message, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if _, hasTools := message["tool_calls"]; hasTools && emptyContent(message["content"]) {
				delete(message, "content")
			}
		}
	}
	payload["messages"] = messages
}

// Consecutive tool messages keep their ids; merging them would break the
// call/result pairing. Assistant messages with tool calls are left alone too.
func mergeConsecutiveMessages(messages []any) []any {
	merged := make([]any, 0, len(messages))
	for _, item := range messages {
		message, ok := item.(map[string]any)
		if !ok {
			merged = append(merged, item)
			continue
		}
		if len(merged) == 0 {
			merged = append(merged, message)
			continue
		}
		previous, ok := merged[len(merged)-1].(map[string]any)
		if !ok || !mergeableMessages(previous, message) {
			merged = append(merged, message)
			continue
		}
		merged[len(merged)-1] = mergeMessages(previous, message)
	}
	return merged
}

func mergeableMessages(a, b map[string]any) bool {
	roleA, _ := a["role"].(string)
	roleB, _ := b["role"].(string)
	if roleA == "" || roleA != roleB || roleA == "tool" {
		return false
	}
	if _, ok := a["tool_calls"]; ok {
		return false
	}
	if _, ok := b["tool_calls"]; ok {
		return false
	}
	return true
}

func mergeMessages(a, b map[string]any) map[string]any {
	merged := make(map[string]any, len(a)+len(b))
	for key, value := range a {
		merged[key] = value
	}
	merged["content"] = mergeContent(a["content"], b["content"])
	if _, ok := merged["name"]; !ok {
		if name, ok := b["name"]; ok {
			merged["name"] = name
		}
	}
	return merged
}

func mergeContent(a, b any) any {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	textA, aIsText := a.(string)
	textB, bIsText := b.(string)
	if aIsText && bIsText {
		switch {
		case strings.TrimSpace(textA) == "":
			return textB
		case strings.TrimSpace(textB) == "":
			return textA
		default:
			return textA + "\n\n" + textB
		}
	}
	partsA, aIsParts := a.([]any)
	partsB, bIsParts := b.([]any)
	switch {
	case aIsParts && bIsParts:
		return append(partsA, partsB...)
	case aIsText:
		return append([]any{map[string]any{"type": "text", "text": textA}}, partsB...)
	case bIsText:
		return append(partsA, map[string]any{"type": "text", "text": textB})
	default:
		return a
	}
}

func emptyContent(value any) bool {
	switch content := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(content) == ""
	case []any:
		return len(content) == 0
	default:
		return false
	}
}
