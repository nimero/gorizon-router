package router

import (
	"encoding/json"
	"net/http"
)

// fillPrompt estimates the prompt when a chat answer was measured but the
// provider reported no usage, so a budget does not count the request as free.
func fillPrompt(modality string, status int, raw []byte, prompt, completion int64) (int64, int64) {
	if modality == "chat" && status >= http.StatusOK && status < http.StatusMultipleChoices && prompt == 0 && completion > 0 {
		prompt = estimatePromptTokens(raw)
	}
	return prompt, completion
}

// estimatePromptTokens is bytes/4 over the request's text. Only text fields
// count: base64 images and JSON structure would inflate the figure.
func estimatePromptTokens(raw []byte) int64 {
	var payload any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return 0
	}
	return int64(textBytes(payload, false)) / 4
}

func textBytes(node any, isText bool) int {
	switch value := node.(type) {
	case string:
		if isText {
			return len(value)
		}
	case []any:
		total := 0
		for _, item := range value {
			total += textBytes(item, isText)
		}
		return total
	case map[string]any:
		total := 0
		for key, item := range value {
			switch key {
			case "content", "text", "system", "input", "prompt", "instructions":
				total += textBytes(item, true)
			case "messages":
				total += textBytes(item, false)
			}
		}
		return total
	}
	return 0
}
