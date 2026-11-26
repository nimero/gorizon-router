package compress_test

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"gorizon-router/internal/compress"
	"gorizon-router/internal/domain"
)

func messagesOf(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	var payload struct {
		Messages []map[string]any `json:"messages"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return payload.Messages
}

func TestTruncatesToolOutputInTheMiddle(t *testing.T) {
	long := strings.Repeat("a", 500)
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"},{"role":"tool","content":"` + long + `"}]}`)

	out, err := compress.Apply(body, domain.CompressionConfig{ToolChars: 100})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	messages := messagesOf(t, out)
	tool := messages[1]["content"].(string)
	if !strings.Contains(tool, "[truncated]") {
		t.Errorf("tool content = %q, want the truncation marker", tool)
	}
	if len(tool) > 100+len("\n...[truncated]...\n") {
		t.Errorf("tool content length = %d, want about 100", len(tool))
	}
	if strings.HasPrefix(tool, "a") && !strings.HasSuffix(tool, "a") || !strings.HasPrefix(tool, "a") {
		t.Errorf("head or tail lost: %q", tool)
	}
}

func TestWindowKeepsSystemAndRecentMessages(t *testing.T) {
	var builder strings.Builder
	builder.WriteString(`{"model":"m","messages":[{"role":"system","content":"rules"}`)
	for i := 0; i < 5; i++ {
		builder.WriteString(`,{"role":"user","content":"` + strings.Repeat("x", 400) + `"}`)
	}
	builder.WriteString(`]}`)

	out, err := compress.Apply([]byte(builder.String()), domain.CompressionConfig{MaxTokens: 100, KeepLast: 2})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	messages := messagesOf(t, out)
	if len(messages) != 3 {
		t.Fatalf("messages = %d, want system + two recent", len(messages))
	}
	if messages[0]["role"] != "system" {
		t.Errorf("first message role = %v, want system kept", messages[0]["role"])
	}
}

func TestWindowDropsOnlyAsManyMessagesAsNeeded(t *testing.T) {
	var builder strings.Builder
	builder.WriteString(`{"model":"m","messages":[`)
	for i := 0; i < 10; i++ {
		if i > 0 {
			builder.WriteByte(',')
		}
		builder.WriteString(`{"role":"user","content":"` + strings.Repeat("x", 400) + `"}`)
	}
	builder.WriteString(`]}`)

	out, err := compress.Apply([]byte(builder.String()), domain.CompressionConfig{MaxTokens: 800, KeepLast: 2})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	messages := messagesOf(t, out)
	if len(messages) <= 2 {
		t.Fatalf("messages = %d, want more than KeepLast after a small trim", len(messages))
	}
	if len(messages) >= 10 {
		t.Fatalf("messages = %d, want the body trimmed under the budget", len(messages))
	}
}

func TestWindowNeverSplitsAToolCallFromItsResult(t *testing.T) {
	body := []byte(`{"model":"m","messages":[
		{"role":"user","content":"` + strings.Repeat("x", 600) + `"},
		{"role":"assistant","content":null,"tool_calls":[{"id":"c1","type":"function","function":{"name":"f","arguments":"{}"}}]},
		{"role":"tool","tool_call_id":"c1","content":"` + strings.Repeat("y", 600) + `"},
		{"role":"user","content":"final"}
	]}`)

	out, err := compress.Apply(body, domain.CompressionConfig{MaxTokens: 50, KeepLast: 2})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	messages := messagesOf(t, out)
	for i, message := range messages {
		if message["role"] != "tool" {
			continue
		}
		if i == 0 || messages[i-1]["role"] != "assistant" {
			t.Fatalf("tool message at %d lost its assistant: %+v", i, messages)
		}
	}
	if len(messages) < 2 || messages[len(messages)-1]["role"] != "user" {
		t.Errorf("messages = %+v, want the last user turn kept", messages)
	}
}

func TestToolTruncationStaysOnRuneBoundaries(t *testing.T) {
	long := strings.Repeat("привет", 200)
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"},{"role":"tool","content":"` + long + `"}]}`)

	out, err := compress.Apply(body, domain.CompressionConfig{ToolChars: 101})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	messages := messagesOf(t, out)
	tool := messages[1]["content"].(string)
	if !utf8.ValidString(tool) {
		t.Fatalf("truncated content is not valid UTF-8: %q", tool)
	}
	if strings.ContainsRune(tool, utf8.RuneError) {
		t.Errorf("truncated content contains a replacement rune")
	}
}

func TestDisabledConfigReturnsTheSameBody(t *testing.T) {
	body := []byte(`{"model":"m","messages":[{"role":"user","content":"hi"}]}`)
	out, err := compress.Apply(body, domain.CompressionConfig{})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if string(out) != string(body) {
		t.Errorf("body changed with compression disabled")
	}
}

func TestInvalidJSONIsAnError(t *testing.T) {
	if _, err := compress.Apply([]byte("{"), domain.CompressionConfig{MaxTokens: 10}); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

// Anthropic carries tool results as blocks inside a user turn, so the window
// must keep an assistant tool_use and the user tool_result that answers it.
func TestWindowNeverSplitsAnthropicToolUseFromItsResult(t *testing.T) {
	body := []byte(`{"model":"m","messages":[
		{"role":"user","content":"` + strings.Repeat("x", 600) + `"},
		{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"f","input":{}}]},
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"` + strings.Repeat("y", 600) + `"}]},
		{"role":"user","content":"final"}
	]}`)

	out, err := compress.Apply(body, domain.CompressionConfig{MaxTokens: 50, KeepLast: 2})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	var uses, results int
	for _, message := range messagesOf(t, out) {
		blocks, _ := message["content"].([]any)
		for _, raw := range blocks {
			block, _ := raw.(map[string]any)
			switch block["type"] {
			case "tool_use":
				uses++
			case "tool_result":
				results++
			}
		}
	}
	if uses != results {
		t.Fatalf("tool_use = %d, tool_result = %d: the pair was split", uses, results)
	}
}

// A tool_result block is the Anthropic form of tool output and obeys the same
// character limit as an OpenAI tool message.
func TestTruncatesAnthropicToolResults(t *testing.T) {
	long := strings.Repeat("z", 4000)
	body := []byte(`{"model":"m","messages":[
		{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"` + long + `"}]}
	]}`)

	out, err := compress.Apply(body, domain.CompressionConfig{ToolChars: 200})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(out) >= len(body) {
		t.Fatalf("body length %d did not shrink from %d", len(out), len(body))
	}
	if !strings.Contains(string(out), "[truncated]") {
		t.Errorf("output = %s, want the truncation marker", out)
	}
	if strings.Contains(string(out), long) {
		t.Error("the tool result survived untouched")
	}
}
