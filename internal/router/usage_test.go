package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUsageReaderCountsOpenAISSE(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
	reader.observe([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n"))
	reader.observe([]byte("data: {\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":20}}\n\ndata: [DONE]\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 10 || completion != 20 {
		t.Errorf("tokens = %d/%d, want 10/20", prompt, completion)
	}
}

func TestUsageReaderUsesTheLargestCumulativeOpenAIUsage(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
	for _, frame := range []string{
		`data: {"choices":[{"delta":{"content":"a"}}],"usage":{"prompt_tokens":12,"completion_tokens":1}}`,
		`data: {"choices":[{"delta":{"content":"b"}}],"usage":{"prompt_tokens":12,"completion_tokens":5}}`,
		`data: {"choices":[{"delta":{"content":"c"}}],"usage":{"prompt_tokens":12,"completion_tokens":9}}`,
	} {
		reader.observe([]byte(frame + "\n\n"))
	}
	prompt, completion := reader.Tokens()
	if prompt != 12 || completion != 9 {
		t.Errorf("tokens = %d/%d, want 12/9", prompt, completion)
	}
}

func TestUsageReaderCountsAnthropicSSE(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
	reader.observe([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":7,\"output_tokens\":1}}}\n\n"))
	reader.observe([]byte("event: message_delta\ndata: {\"type\":\"message_delta\",\"usage\":{\"output_tokens\":9}}\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 7 || completion != 9 {
		t.Errorf("tokens = %d/%d, want 7/9", prompt, completion)
	}
}

func TestUsageReaderEstimatesFromContentDeltas(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "chat")
	reader.observe([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"))
	reader.observe([]byte("data: [DONE]\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 0 || completion != int64(len("hello")/4) {
		t.Errorf("tokens = %d/%d, want 0/%d", prompt, completion, len("hello")/4)
	}
}

func TestUsageReaderSkipsEstimateForNonChat(t *testing.T) {
	reader := newUsageReader(io.NopCloser(strings.NewReader("")), "image")
	reader.observe([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"aGVsbG8=\"}}]}\n\n"))
	prompt, completion := reader.Tokens()
	if prompt != 0 || completion != 0 {
		t.Errorf("tokens = %d/%d, want 0/0", prompt, completion)
	}
}

func TestUsageReaderToleratesSplitLines(t *testing.T) {
	body := "data: {\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":4}}\n\n"
	reader := newUsageReader(io.NopCloser(strings.NewReader(body)), "chat")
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

func TestUsageTokensReadsOpenAIAndAnthropicShapes(t *testing.T) {
	prompt, completion := usageTokens([]byte(`{"usage":{"prompt_tokens":11,"completion_tokens":22}}`))
	if prompt != 11 || completion != 22 {
		t.Errorf("openai tokens = %d/%d", prompt, completion)
	}
	prompt, completion = usageTokens([]byte(`{"usage":{"input_tokens":7,"output_tokens":9}}`))
	if prompt != 7 || completion != 9 {
		t.Errorf("anthropic tokens = %d/%d", prompt, completion)
	}
}

func TestUsageTokensFromTailFindsTheObject(t *testing.T) {
	tail := []byte(`{"id":"x"},"usage" : {"prompt_tokens":5,"completion_tokens":6}} trailing`)
	prompt, completion := usageTokensFromTail(tail)
	if prompt != 5 || completion != 6 {
		t.Errorf("tail tokens = %d/%d, want 5/6", prompt, completion)
	}
}

func TestWriteMeasuredDoesNotEstimateErrorBodies(t *testing.T) {
	body := `{"error":{"message":"` + strings.Repeat("x", 400) + `"}}`
	resp := &http.Response{
		StatusCode: http.StatusBadRequest,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
	recorder := httptest.NewRecorder()
	prompt, completion, _ := (&Server{}).writeMeasured(recorder, resp, "chat")
	if prompt != 0 || completion != 0 {
		t.Errorf("error response tokens = %d/%d, want 0/0", prompt, completion)
	}
}

func TestLargeResponsesReadUsageFromTheTail(t *testing.T) {
	body := `{"id":"big","choices":[{"message":{"content":"` +
		strings.Repeat("x", maxCacheBody+1024) +
		`"}}],"usage":{"prompt_tokens":12,"completion_tokens":34}}`

	t.Run("cacheable", func(t *testing.T) {
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		recorder := httptest.NewRecorder()
		prompt, completion, _ := (&Server{}).writeCacheable(
			recorder, httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil),
			1, "hash", "m", "chat", resp,
		)
		if prompt != 12 || completion != 34 {
			t.Errorf("cacheable tokens = %d/%d, want 12/34", prompt, completion)
		}
	})

	t.Run("measured", func(t *testing.T) {
		resp := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
		}
		recorder := httptest.NewRecorder()
		prompt, completion, _ := (&Server{}).writeMeasured(recorder, resp, "chat")
		if prompt != 12 || completion != 34 {
			t.Errorf("measured tokens = %d/%d, want 12/34", prompt, completion)
		}
	})
}

// An envelope without generated text has nothing to estimate: the id, model
// and timestamps around it are not billable output.
func TestEstimateUsageOnlyForChat(t *testing.T) {
	body := []byte(`{"data":"` + strings.Repeat("x", 400) + `"}`)
	if prompt, completion := estimateUsage(body, "chat"); prompt != 0 || completion != 0 {
		t.Errorf("chat estimate = %d/%d, want 0/0 without generated text", prompt, completion)
	}
	for _, modality := range []string{"image", "tts", "stt", "video", "embedding"} {
		if prompt, completion := estimateUsage(body, modality); prompt != 0 || completion != 0 {
			t.Errorf("%s estimate = %d/%d, want 0/0", modality, prompt, completion)
		}
	}
}
