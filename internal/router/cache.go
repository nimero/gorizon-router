package router

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/responsecache"
)

const (
	maxCacheBody = 8 << 20
	maxUsageTail = 64 << 10
)

func modalityForPath(path string) string {
	switch {
	case path == "/v1/rerank":
		return "rerank"
	case strings.HasPrefix(path, "/v1/embeddings"):
		return "embedding"
	case path == "/v1/audio/speech":
		return "tts"
	case strings.HasPrefix(path, "/v1/audio/transcriptions"), strings.HasPrefix(path, "/v1/audio/translations"):
		return "stt"
	case strings.HasPrefix(path, "/v1/images/"):
		return "image"
	case strings.HasPrefix(path, "/v1/video/"):
		return "video"
	default:
		return "chat"
	}
}

// cacheEligible follows module 5: embeddings and TTS cache by default, chat
// only at temperature 0 unless the key or the request opts in.
func cacheEligible(key domain.ClientKey, r *http.Request, modality string, shape requestShape) bool {
	if key.CacheEnabled || strings.EqualFold(r.Header.Get("X-Gorizon-Cache"), "true") {
		return true
	}
	if modality == "embedding" || modality == "tts" {
		return true
	}
	return modality == "chat" && shape.Temperature != nil && *shape.Temperature == 0
}

// writeCached replays a stored non-stream response. Only non-stream requests
// consult the cache: a whole completion in one frame is not a stream.
func writeCached(w http.ResponseWriter, entry responsecache.Entry) {
	w.Header().Set("X-Gorizon-Cache", "hit")

	contentType := entry.ContentType
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(entry.Body)
}

func (s *Server) writeCacheable(w http.ResponseWriter, r *http.Request, keyID int64, hash, model, modality string, resp *http.Response, beforeWrite ...func(int64, int64)) (int64, int64, string) {
	body, fits, err := readBounded(resp.Body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_read_failed", "could not read the upstream response")
		return 0, 0, ""
	}
	contentType := resp.Header.Get("Content-Type")
	encoding := resp.Header.Get("Content-Encoding")
	if !fits {
		prompt, completion := usageTokens(body)
		callBeforeWrite(beforeWrite, prompt, completion)
		if encoding != "" {
			w.Header().Set("Content-Encoding", encoding)
		}
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(resp.StatusCode)
		tail := &tailBuffer{limit: maxUsageTail}
		_, _ = w.Write(body)
		_, _ = io.Copy(io.MultiWriter(w, tail), resp.Body)
		if prompt == 0 && completion == 0 {
			prompt, completion = usageTokensFromTail(tail.data)
		}
		return prompt, completion, subProviderOf(body)
	}

	prompt, completion := usageTokens(body)
	if prompt == 0 && completion == 0 {
		prompt, completion = estimateUsage(body, modality)
	}
	callBeforeWrite(beforeWrite, prompt, completion)
	if encoding != "" {
		w.Header().Set("Content-Encoding", encoding)
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)

	if encoding == "" {
		s.responses.StoreAsync(responsecache.Entry{
			ClientKeyID:      keyID,
			Hash:             hash,
			Model:            model,
			Modality:         modality,
			ContentType:      contentType,
			Body:             body,
			PromptTokens:     prompt,
			CompletionTokens: completion,
		})
	}
	return prompt, completion, subProviderOf(body)
}

// readBounded buffers up to maxCacheBody bytes. When the body is larger the
// caller streams the prefix it already holds and the rest of the reader.
func readBounded(body io.Reader) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxCacheBody+1))
	if err != nil {
		return nil, false, err
	}
	return data, len(data) <= maxCacheBody, nil
}

func subProviderOf(body []byte) string {
	var payload struct {
		Provider string `json:"provider"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}
	return payload.Provider
}

func usageTokens(body []byte) (int64, int64) {
	var payload struct {
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
			InputTokens      int64 `json:"input_tokens"`
			OutputTokens     int64 `json:"output_tokens"`
		} `json:"usage"`
	}
	_ = json.Unmarshal(body, &payload)
	prompt := payload.Usage.PromptTokens
	if prompt == 0 {
		prompt = payload.Usage.InputTokens
	}
	completion := payload.Usage.CompletionTokens
	if completion == 0 {
		completion = payload.Usage.OutputTokens
	}
	return prompt, completion
}

// estimateUsage is the last-resort bytes/4 estimate. It measures the generated
// text only: counting the whole envelope would charge a client for ids, model
// names and timestamps. Image, audio and video payloads carry bytes that are
// not tokens, so they get no estimate at all.
func estimateUsage(body []byte, modality string) (int64, int64) {
	if modality != "chat" || len(body) == 0 {
		return 0, 0
	}
	return 0, generatedText(body) / 4
}

// generatedText counts the completion text in the response shapes the router
// proxies: Chat Completions, Anthropic Messages and the Responses API.
func generatedText(body []byte) int64 {
	var payload struct {
		Choices []struct {
			Text    string `json:"text"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			Delta struct {
				Content string `json:"content"`
			} `json:"delta"`
		} `json:"choices"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		Output []struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return 0
	}
	total := 0
	for _, choice := range payload.Choices {
		total += len(choice.Text) + len(choice.Message.Content) + len(choice.Delta.Content)
	}
	for _, block := range payload.Content {
		total += len(block.Text)
	}
	for _, item := range payload.Output {
		for _, block := range item.Content {
			total += len(block.Text)
		}
	}
	return int64(total)
}

// writeMeasured buffers a small JSON response to read its usage before
// sending it. Non-JSON bodies keep streaming through writeResponse.
func (s *Server) writeMeasured(w http.ResponseWriter, resp *http.Response, modality string, beforeWrite ...func(int64, int64)) (int64, int64, string) {
	body, fits, err := readBounded(resp.Body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "upstream_read_failed", "could not read the upstream response")
		return 0, 0, ""
	}
	if !fits {
		prompt, completion := usageTokens(body)
		callBeforeWrite(beforeWrite, prompt, completion)
		copyResponseHeaders(w.Header(), resp.Header)
		w.WriteHeader(resp.StatusCode)
		_, _ = w.Write(body)
		tail := &tailBuffer{limit: maxUsageTail}
		_, _ = io.Copy(io.MultiWriter(w, tail), resp.Body)
		if prompt == 0 && completion == 0 {
			prompt, completion = usageTokensFromTail(tail.data)
		}
		return prompt, completion, subProviderOf(body)
	}
	prompt, completion := usageTokens(body)
	if prompt == 0 && completion == 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		prompt, completion = estimateUsage(body, modality)
	}
	callBeforeWrite(beforeWrite, prompt, completion)
	copyResponseHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
	return prompt, completion, subProviderOf(body)
}

func callBeforeWrite(hooks []func(int64, int64), prompt, completion int64) {
	if len(hooks) > 0 && hooks[0] != nil {
		hooks[0](prompt, completion)
	}
}

// tailBuffer keeps the last limit bytes written through it.
type tailBuffer struct {
	data  []byte
	limit int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if len(b.data) > b.limit {
		copy(b.data, b.data[len(b.data)-b.limit:])
		b.data = b.data[:b.limit]
	}
	return len(p), nil
}

// usageTokensFromTail extracts a usage object from the tail of a JSON response
// that was too large to buffer completely.
func usageTokensFromTail(tail []byte) (int64, int64) {
	index := bytes.LastIndex(tail, []byte(`"usage"`))
	if index < 0 {
		return 0, 0
	}
	rest := tail[index+len(`"usage"`):]
	colon := bytes.IndexByte(rest, ':')
	if colon < 0 {
		return 0, 0
	}
	object, ok := jsonObject(rest[colon+1:])
	if !ok {
		return 0, 0
	}
	raw := append([]byte(`{"usage":`), object...)
	raw = append(raw, '}')
	var payload struct {
		Usage usageBlock `json:"usage"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0, 0
	}
	return maxInt64(payload.Usage.PromptTokens, payload.Usage.InputTokens),
		maxInt64(payload.Usage.CompletionTokens, payload.Usage.OutputTokens)
}

func jsonObject(raw []byte) ([]byte, bool) {
	start := bytes.IndexByte(raw, '{')
	if start < 0 {
		return nil, false
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(raw); i++ {
		ch := raw[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return raw[start : i+1], true
			}
		}
	}
	return nil, false
}
