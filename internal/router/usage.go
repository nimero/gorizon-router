package router

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"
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
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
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
	prompt := maxInt64(usage.Usage.PromptTokens, usage.Usage.InputTokens)
	prompt = maxInt64(prompt, usage.Message.Usage.InputTokens)
	prompt = maxInt64(prompt, usage.Response.Usage.InputTokens)
	completion := maxInt64(usage.Usage.CompletionTokens, usage.Usage.OutputTokens)
	completion = maxInt64(completion, usage.Message.Usage.OutputTokens)
	completion = maxInt64(completion, usage.Response.Usage.OutputTokens)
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
