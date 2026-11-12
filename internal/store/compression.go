package store

import (
	"encoding/json"
	"fmt"

	"gorizon-router/internal/domain"
)

// parseCompression decodes compression_config_json:
// {"max_tokens":6000,"keep_last":6,"tool_chars":4000}.
func parseCompression(raw string) (domain.CompressionConfig, error) {
	var cfg domain.CompressionConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return domain.CompressionConfig{}, fmt.Errorf("parse compression_config_json: %w", err)
	}
	if cfg.MaxTokens < 0 || cfg.KeepLast < 0 || cfg.ToolChars < 0 {
		return domain.CompressionConfig{}, fmt.Errorf("compression config has a negative value: %+v", cfg)
	}
	return cfg, nil
}
