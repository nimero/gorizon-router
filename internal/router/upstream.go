package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"gorizon-router/internal/domain"
)

// applyUpstreamPolicy rewrites a JSON request body with a model's aggregator
// policy: the "provider" object (order, ignore, quantizations, sort) and any
// extra body fields. A request without a policy passes through byte-identical.
func applyUpstreamPolicy(body io.ReadSeeker, shape requestShape, cfg domain.UpstreamConfig) (io.ReadSeeker, requestShape, error) {
	if cfg.Empty() || shape.Raw == nil {
		return body, shape, nil
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return nil, shape, fmt.Errorf("router: rewind body: %w", err)
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return nil, shape, fmt.Errorf("router: read body: %w", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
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
