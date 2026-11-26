package router

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"gorizon-router/internal/translate"
)

// usageReader observes SSE frames as they pass through and keeps the largest
// cumulative prompt/completion totals. It never buffers the whole stream.
type usageReader struct {
	body     io.ReadCloser
	modality string

	mu           sync.Mutex
	pending      []byte
	bytes        int64
	contentBytes int64
	prompt       int64
	completion   int64
	provider     string
}

func newUsageReader(body io.ReadCloser, modality string) *usageReader {
	return &usageReader{body: body, modality: modality}
}

func (u *usageReader) Read(p []byte) (int, error) {
	n, err := u.body.Read(p)
	if n > 0 {
		u.observe(p[:n])
	}
	return n, err
}

func (u *usageReader) Close() error { return u.body.Close() }

// Tokens returns the accumulated prompt and completion tokens.
func (u *usageReader) Tokens() (int64, int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.prompt > 0 || u.completion > 0 {
		return u.prompt, u.completion
	}
	if u.modality == "chat" && u.contentBytes > 0 {
		// Only the generated text is measured: it is the completion, not the
		// prompt the client already sent.
		return 0, u.contentBytes / 4
	}
	return 0, 0
}

// Provider returns the aggregator's reported sub-provider, if any.
func (u *usageReader) Provider() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.provider
}

func (u *usageReader) observe(chunk []byte) {
	u.mu.Lock()
	defer u.mu.Unlock()

	u.bytes += int64(len(chunk))
	u.pending = append(u.pending, chunk...)
	for {
		index := bytes.IndexByte(u.pending, '\n')
		if index < 0 {
			break
		}
		line := string(u.pending[:index])
		u.pending = u.pending[index+1:]
		u.observeLine(strings.TrimSuffix(line, "\r"))
	}
	if len(u.pending) > 1<<20 {
		u.pending = nil
	}
}

type sseUsage struct {
	Provider string     `json:"provider"`
	Usage    usageBlock `json:"usage"`
	Message  struct {
		Usage usageBlock `json:"usage"`
	} `json:"message"`
	Response struct {
		Usage usageBlock `json:"usage"`
	} `json:"response"`
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
	Delta struct {
		Text string `json:"text"`
	} `json:"delta"`
}

type usageBlock struct {
	PromptTokens             int64 `json:"prompt_tokens"`
	CompletionTokens         int64 `json:"completion_tokens"`
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
}

// usageTotals folds one reported usage block into billable totals. A native
// Anthropic response reports cached prompt tokens apart from input tokens, so
// the shared helper adds them back the same way the translators do.
func usageTotals(usage usageBlock) (int64, int64) {
	input := maxInt64(usage.PromptTokens, usage.InputTokens)
	completion := maxInt64(usage.CompletionTokens, usage.OutputTokens)
	return translate.PromptCompletion(input, completion,
		usage.CacheReadInputTokens, usage.CacheCreationInputTokens)
}

func (u *usageReader) observeLine(line string) {
	if !strings.HasPrefix(line, "data:") {
		return
	}
	payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
	if payload == "" || payload == "[DONE]" {
		return
	}
	var usage sseUsage
	if err := json.Unmarshal([]byte(payload), &usage); err != nil {
		return
	}
	if usage.Provider != "" {
		u.provider = usage.Provider
	}
	var prompt, completion int64
	for _, block := range []usageBlock{usage.Usage, usage.Message.Usage, usage.Response.Usage} {
		reportedPrompt, reportedCompletion := usageTotals(block)
		prompt = maxInt64(prompt, reportedPrompt)
		completion = maxInt64(completion, reportedCompletion)
	}
	u.prompt = maxInt64(u.prompt, prompt)
	u.completion = maxInt64(u.completion, completion)
	for _, choice := range usage.Choices {
		u.contentBytes += int64(len(choice.Delta.Content))
	}
	u.contentBytes += int64(len(usage.Delta.Text))
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
