package router

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
)

// conversationSessionID derives a stable session id for providers that pin a
// conversation to one backend. A conversation is identified by the calling
// key plus its opening turns (system prompt and first user message), which
// stay the same while the history grows. Only a digest leaves the router.
func conversationSessionID(r *http.Request, body []byte) string {
	sum := sha256.New()
	sum.Write([]byte(clientCredential(r)))
	sum.Write([]byte{0})
	sum.Write(conversationOpening(body))
	return "gzr-" + hex.EncodeToString(sum.Sum(nil))[:32]
}

func clientCredential(r *http.Request) string {
	if value := r.Header.Get("Authorization"); value != "" {
		return value
	}
	return r.Header.Get("x-api-key")
}

// conversationOpening returns the parts of a Chat Completions, Anthropic
// Messages or Responses body that do not change as a dialogue continues.
func conversationOpening(body []byte) []byte {
	var payload struct {
		System       json.RawMessage   `json:"system"`
		Instructions json.RawMessage   `json:"instructions"`
		Messages     []json.RawMessage `json:"messages"`
		Input        json.RawMessage   `json:"input"`
	}
	if len(body) == 0 || json.Unmarshal(body, &payload) != nil {
		return nil
	}
	opening := []json.RawMessage{payload.System, payload.Instructions}
	turns := payload.Messages
	if len(turns) == 0 && len(payload.Input) > 0 {
		var items []json.RawMessage
		if json.Unmarshal(payload.Input, &items) == nil {
			turns = items
		} else {
			opening = append(opening, payload.Input)
		}
	}
	for _, turn := range turns {
		opening = append(opening, turn)
		var head struct {
			Role string `json:"role"`
		}
		if json.Unmarshal(turn, &head) == nil && head.Role == "user" {
			break
		}
	}
	out, err := json.Marshal(opening)
	if err != nil {
		return nil
	}
	return out
}
