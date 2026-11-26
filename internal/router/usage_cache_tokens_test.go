package router

import (
	"io"
	"strings"
	"testing"
)

// A native Anthropic response reports cached prompt tokens apart from
// input_tokens. The translator adds them back, so the native path must too,
// or the same conversation is billed differently depending on the route.
func TestNativeAnthropicUsageCountsCacheTokens(t *testing.T) {
	body := []byte(`{"id":"msg_1","usage":{"input_tokens":10,"output_tokens":4,` +
		`"cache_read_input_tokens":6,"cache_creation_input_tokens":2}}`)
	if prompt, completion := usageTokens(body); prompt != 18 || completion != 4 {
		t.Fatalf("non-stream tokens = %d/%d, want 18/4", prompt, completion)
	}

	frames := "event: message_start\n"
	frames += `data: {"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":0,` +
		`"cache_read_input_tokens":6,"cache_creation_input_tokens":2}}}` + "\n\n"
	frames += "event: message_delta\n"
	frames += `data: {"type":"message_delta","usage":{"output_tokens":4}}` + "\n\n"

	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
	reader.observe([]byte(frames))
	prompt, completion := reader.Tokens()
	if prompt != 18 || completion != 4 {
		t.Fatalf("stream tokens = %d/%d, want 18/4", prompt, completion)
	}
}
