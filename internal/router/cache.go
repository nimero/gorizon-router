package router

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/responsecache"
)

const maxCacheBody = 8 << 20

func modalityForPath(path string) string {
	switch {
	case path == "/v1/rerank", strings.HasPrefix(path, "/v1/embeddings"):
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

// writeCached replays a stored response. A stream request gets a one-event
// SSE response, which is the fastest shape a cache hit can take.
func writeCached(w http.ResponseWriter, stream bool, entry responsecache.Entry) {
	w.Header().Set("X-Gorizon-Cache", "hit")
	flusher, _ := w.(http.Flusher)
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		body := strings.ReplaceAll(string(entry.Body), "\r\n", "\n")
		body = strings.ReplaceAll(body, "\r", "\n")
		body = strings.ReplaceAll(body, "\n", "\ndata: ")
		_, _ = io.WriteString(w, "data: "+body+"\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	contentType := entry.ContentType
	if contentType == "" {
		contentType = "application/json"
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(entry.Body)
}

func (s *Server) writeCacheable(w http.ResponseWriter, r *http.Request, keyID int64, hash, model, modality string, resp *http.Response) (int64, int64, string) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCacheBody+1))
	if err != nil || len(body) > maxCacheBody {
		writeError(w, http.StatusBadGateway, "upstream_read_failed", "could not read the upstream response")
		return 0, 0, ""
	}

	contentType := resp.Header.Get("Content-Type")
	encoding := resp.Header.Get("Content-Encoding")
	prompt, completion := usageTokens(body)
	if encoding == "" {
		_ = s.responses.Store(r.Context(), responsecache.Entry{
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

	if encoding != "" {
		w.Header().Set("Content-Encoding", encoding)
	}
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
	return prompt, completion, subProviderOf(body)
}

// subProviderOf reads the aggregator's chosen host from a JSON response body.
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
		} `json:"usage"`
	}
	_ = json.Unmarshal(body, &payload)
	if payload.Usage.PromptTokens == 0 && payload.Usage.CompletionTokens == 0 && len(body) > 0 {
		// Providers without a usage block still consume tokens; keep TPM honest
		// with the same bytes/4 estimate used for conditional routing.
		return int64(len(body) / 4), 0
	}
	return payload.Usage.PromptTokens, payload.Usage.CompletionTokens
}

// writeMeasured buffers a small JSON response to read its usage before
// sending it. Non-JSON bodies keep streaming through writeResponse.
func (s *Server) writeMeasured(w http.ResponseWriter, resp *http.Response) (int64, int64, string) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxCacheBody+1))
	if err != nil || len(body) > maxCacheBody {
		writeError(w, http.StatusBadGateway, "upstream_read_failed", "could not read the upstream response")
		return 0, 0, ""
	}
	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	_, _ = w.Write(body)
	prompt, completion := usageTokens(body)
	return prompt, completion, subProviderOf(body)
}
