package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"gorizon-router/internal/domain"
)

const (
	chatCompletionsPath = "/v1/chat/completions"
	maxUsageLine        = 1 << 20
	maxRejectionPeek    = 4 << 10
)

// requestStreamUsage asks an OpenAI-style upstream to report token usage in the
// stream. Without it most providers send none and the cost has to be guessed.
func requestStreamUsage(body io.ReadSeeker, shape requestShape, provider domain.Provider) (io.ReadSeeker, requestShape, bool, error) {
	if !shape.Stream || shape.Raw == nil || upstreamProtocol(provider) != domain.ProtocolOpenAI ||
		upstreamPath(shape.ClientPath, shape) != chatCompletionsPath || streamIncludesUsage(shape.Raw) {
		return body, shape, false, nil
	}
	payload, err := decodeJSONObject(shape.Raw)
	if err != nil {
		return nil, shape, false, fmt.Errorf("router: parse body for stream usage: %w", err)
	}
	options, ok := payload["stream_options"].(map[string]any)
	if !ok {
		options = map[string]any{}
	}
	options["include_usage"] = true
	payload["stream_options"] = options
	mutated, err := json.Marshal(payload)
	if err != nil {
		return nil, shape, false, fmt.Errorf("router: encode body with stream usage: %w", err)
	}
	shape.Raw = mutated
	shape.Size = int64(len(mutated))
	return bytes.NewReader(mutated), shape, true, nil
}

// rejectedStreamUsage reports a 400 that names the added option. The body is put
// back when it does not, so the client still receives the provider's error.
func rejectedStreamUsage(resp *http.Response) bool {
	if resp.StatusCode != http.StatusBadRequest {
		return false
	}
	peek, err := io.ReadAll(io.LimitReader(resp.Body, maxRejectionPeek))
	text := string(peek)
	if err == nil && (strings.Contains(text, "stream_options") || strings.Contains(text, "include_usage")) {
		return true
	}
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(peek), resp.Body), resp.Body}
	return false
}

// usageHider removes the usage-only chunk from a stream whose client did not ask
// for it: such a chunk has an empty choices array that clients may index into.
type usageHider struct {
	src       io.ReadCloser
	chunk     []byte
	pending   []byte
	out       bytes.Buffer
	skipBlank bool
	err       error
}

func newUsageHider(src io.ReadCloser) *usageHider {
	return &usageHider{src: src, chunk: make([]byte, 32<<10)}
}

func (h *usageHider) Read(p []byte) (int, error) {
	for h.out.Len() == 0 {
		if h.err != nil {
			return 0, h.err
		}
		n, err := h.src.Read(h.chunk)
		h.pending = append(h.pending, h.chunk[:n]...)
		for {
			end := bytes.IndexByte(h.pending, '\n')
			if end < 0 {
				break
			}
			h.line(h.pending[:end+1])
			h.pending = h.pending[end+1:]
		}
		if err != nil || len(h.pending) > maxUsageLine {
			h.out.Write(h.pending)
			h.pending = nil
			h.err = err
		}
	}
	return h.out.Read(p)
}

func (h *usageHider) line(line []byte) {
	text := bytes.TrimRight(line, "\r\n")
	if h.skipBlank {
		h.skipBlank = false
		if len(text) == 0 {
			return
		}
	}
	if usageOnlyChunk(text) {
		h.skipBlank = true
		return
	}
	h.out.Write(line)
}

func usageOnlyChunk(line []byte) bool {
	payload, ok := bytes.CutPrefix(line, []byte("data:"))
	if !ok || !bytes.Contains(payload, []byte(`"usage"`)) {
		return false
	}
	var chunk struct {
		Choices []json.RawMessage `json:"choices"`
		Usage   map[string]any    `json:"usage"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(payload), &chunk); err != nil {
		return false
	}
	return len(chunk.Choices) == 0 && chunk.Usage != nil
}

func (h *usageHider) Close() error { return h.src.Close() }
