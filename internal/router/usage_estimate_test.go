package router

import (
	"io"
	"strings"
	"testing"
)

func TestStreamEstimateCountsGeneratedTextAsCompletion(t *testing.T) {
	frames := "data: {\"choices\":[{\"delta\":{\"content\":\"hello there\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\" friend\"}}]}\n\n"
	reader := newUsageReader(io.NopCloser(strings.NewReader(frames)), "chat")
	if _, err := io.ReadAll(reader); err != nil {
		t.Fatalf("read: %v", err)
	}
	prompt, completion := reader.Tokens()
	if prompt != 0 {
		t.Errorf("prompt = %d, want 0: the estimate covers generated text only", prompt)
	}
	if want := int64(len("hello there friend") / 4); completion != want {
		t.Errorf("completion = %d, want %d", completion, want)
	}
}

func TestEstimateUsageReadsTheContentNotTheEnvelope(t *testing.T) {
	body := []byte(`{"id":"chatcmpl-1","object":"chat.completion","created":1,"model":"m",` +
		`"system_fingerprint":"fp_0123456789abcdef","choices":[{"index":0,"finish_reason":"stop",` +
		`"message":{"role":"assistant","content":"hi"}}],` +
		`"usage":{"prompt_tokens":0,"completion_tokens":0}}`)
	prompt, completion := estimateUsage(body, "chat")
	if prompt != 0 {
		t.Errorf("prompt = %d, want 0", prompt)
	}
	if want := int64(len("hi") / 4); completion != want {
		t.Errorf("completion = %d, want %d from the content alone", completion, want)
	}
	if completion >= int64(len(body)/4) {
		t.Errorf("completion = %d still tracks the whole body (%d bytes)", completion, len(body))
	}
}

func TestEstimateUsageUnderstandsAnthropicAndResponsesBodies(t *testing.T) {
	anthropic := []byte(`{"id":"msg_1","type":"message","role":"assistant",` +
		`"content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn"}`)
	if _, completion := estimateUsage(anthropic, "chat"); completion != int64(len("hello")/4) {
		t.Errorf("anthropic completion = %d", completion)
	}

	responses := []byte(`{"id":"resp_1","object":"response","output":[{"type":"message","content":` +
		`[{"type":"output_text","text":"hey"}]}]}`)
	if _, completion := estimateUsage(responses, "chat"); completion != int64(len("hey")/4) {
		t.Errorf("responses completion = %d", completion)
	}
}

func TestEstimateUsageStaysEmptyWithoutText(t *testing.T) {
	if prompt, completion := estimateUsage([]byte(`{"id":"x"}`), "chat"); prompt != 0 || completion != 0 {
		t.Errorf("estimate = %d/%d for a body without text", prompt, completion)
	}
	if prompt, completion := estimateUsage([]byte(`{"id":"x"}`), "image"); prompt != 0 || completion != 0 {
		t.Errorf("estimate = %d/%d for a non-chat modality", prompt, completion)
	}
}
