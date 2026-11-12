package domain

// CompressionConfig is a client key's context-compression policy.
type CompressionConfig struct {
	MaxTokens int `json:"max_tokens"` // estimated prompt budget; 0 disables the sliding window
	KeepLast  int `json:"keep_last"`  // recent messages kept besides system prompts; 0 uses the default
	ToolChars int `json:"tool_chars"` // tool outputs longer than this are truncated; 0 disables it
}

// Enabled reports whether any compression applies.
func (c CompressionConfig) Enabled() bool {
	return c.MaxTokens > 0 || c.ToolChars > 0
}
