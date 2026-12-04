package router

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"time"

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
	since        time.Time
	firstContent time.Duration
}

// FirstContent is how long after since the first generated output arrived, or
// zero when none did.
func (u *usageReader) FirstContent() time.Duration {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.firstContent
}

// markContent is called with the lock held.
func (u *usageReader) markContent() {
	if u.firstContent == 0 && !u.since.IsZero() {
		u.firstContent = max(time.Since(u.since), time.Millisecond)
	}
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
			Content          string            `json:"content"`
			ReasoningContent string            `json:"reasoning_content"`
			Reasoning        string            `json:"reasoning"`
			ToolCalls        []json.RawMessage `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Delta struct {
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		PartialJSON string `json:"partial_json"`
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

// usageTotals makes billable totals. Native Anthropic reports cached prompt
// tokens apart from input tokens, so they are added back.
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
	// Responses events carry delta as a plain string, so they are recognized by type.
	if strings.Contains(payload, `"type":"response.`) && strings.Contains(payload, `.delta"`) {
		u.markContent()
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
		delta := choice.Delta
		if delta.Content != "" || delta.ReasoningContent != "" || delta.Reasoning != "" || len(delta.ToolCalls) > 0 {
			u.markContent()
		}
	}
	if usage.Delta.Text != "" || usage.Delta.Thinking != "" || usage.Delta.PartialJSON != "" {
		u.markContent()
	}
	u.contentBytes += int64(len(usage.Delta.Text))
}

func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
