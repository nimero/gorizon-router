package router

import (
	"io"
	"strings"
	"testing"
)

func TestUsageReaderCountsOpenAISSE(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")))
	reader.observe([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
	reader.observe([]byte("data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":20}}\n\ndata: [DONE]\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 10 || completion != 20 {
		t.Errorf("tokens = %d/%d, want 10/20", prompt, completion)
	}
}

func TestUsageReaderCountsAnthropicSSE(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")))
	reader.observe([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n\n"))
	reader.observe([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":9}}\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 7 || completion != 10 {
		t.Errorf("tokens = %d/%d, want 7/10", prompt, completion)
	}
}

func TestUsageReaderEstimatesWhenNoUsageChunkArrives(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")))
	reader.observe([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"))
	reader.observe([]byte("data: [DONE]\n\n"))
	prompt, _ := reader.Tokens()
	if prompt <= 0 {
		t.Error("a stream without usage did not count an estimate")
	}
}

func TestUsageReaderToleratesSplitLines(t *testing.T) {
	body := "data: {\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":4}}\n\n"
	reader := newUsageReader(io.NopCloser(strings.NewReader(body)))
	buf := make([]byte, 9)
	for {
		_, err := reader.Read(buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read: %v", err)
		}
	}
	prompt, completion := reader.Tokens()
	if prompt != 3 || completion != 4 {
		t.Errorf("tokens = %d/%d, want 3/4", prompt, completion)
	}
}
