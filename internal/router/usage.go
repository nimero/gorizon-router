package router

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"sync"
)

// usageReader observes SSE frames as they pass through and keeps the last
// prompt/completion totals. It never buffers the whole stream.
type usageReader struct {
	body io.ReadCloser

	mu         sync.Mutex
	pending    []byte
	bytes      int64
	prompt     int64
	completion int64
}

func newUsageReader(body io.ReadCloser) *usageReader {
	return &usageReader{body: body}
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
	if u.prompt == 0 && u.completion == 0 && u.bytes > 0 {
		return u.bytes / 4, 0
	}
	return u.prompt, u.completion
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
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
		InputTokens      int64 `json:"input_tokens"`
		OutputTokens     int64 `json:"output_tokens"`
	} `json:"usage"`
	Message struct {
		Usage struct {
			InputTokens  int64 `json:"input_tokens"`
			OutputTokens int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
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
	u.prompt += usage.Usage.PromptTokens + usage.Usage.InputTokens + usage.Message.Usage.InputTokens
	u.completion += usage.Usage.CompletionTokens + usage.Usage.OutputTokens + usage.Message.Usage.OutputTokens
}
