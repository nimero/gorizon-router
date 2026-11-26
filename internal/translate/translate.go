// Package translate converts requests, responses and SSE streams between the
// OpenAI Chat Completions and Anthropic Messages wire formats. The functions
// are pure: no network, no stored state.
package translate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// DefaultMaxTokens is used when an OpenAI request omits max_tokens and the
// target requires one. main overrides it from GORIZON_DEFAULT_MAX_TOKENS.
var DefaultMaxTokens int64 = 4096

// UnsupportedError reports a request feature the target protocol cannot carry.
// The router maps it to 400 unsupported_for_provider.
type UnsupportedError struct {
	Feature string
	Reason  string
}

func (e *UnsupportedError) Error() string {
	if e.Reason == "" {
		return "unsupported_for_provider: " + e.Feature
	}
	return "unsupported_for_provider: " + e.Reason
}

// IsUnsupported reports whether err carries an UnsupportedError.
func IsUnsupported(err error) bool {
	_, ok := err.(*UnsupportedError)
	return ok
}

// PromptCompletion folds one usage report into billable totals. Anthropic
// reports cache reads and cache writes apart from input tokens; for billing
// they are prompt tokens. Both the native path and the translators use this so
// a cached prompt is charged the same way either way.
func PromptCompletion(input, output, cacheRead, cacheCreation int64) (int64, int64) {
	return input + cacheRead + cacheCreation, output
}

func decodeObject(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var payload map[string]any
	if err := dec.Decode(&payload); err != nil {
		return nil, fmt.Errorf("translate: decode json: %w", err)
	}
	if payload == nil {
		return nil, fmt.Errorf("translate: body must be a JSON object")
	}
	return payload, nil
}

func marshalObject(payload map[string]any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("translate: encode json: %w", err)
	}
	return raw, nil
}

func intValue(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case float64:
		return int64(v), true
	case int:
		return int64(v), true
	case int64:
		return v, true
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func floatValue(value any) (float64, bool) {
	switch v := value.(type) {
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func boolValue(value any) (bool, bool) {
	b, ok := value.(bool)
	return b, ok
}

func textOf(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		var out bytes.Buffer
		for _, item := range v {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if text, ok := block["text"].(string); ok {
				if out.Len() > 0 {
					out.WriteString("\n\n")
				}
				out.WriteString(text)
			}
		}
		return out.String()
	default:
		return ""
	}
}

func stringField(object map[string]any, key string) string {
	value, _ := object[key].(string)
	return value
}

func blockType(object map[string]any) string {
	value, _ := object["type"].(string)
	return value
}
