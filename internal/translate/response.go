package translate

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// AnthropicResponseToOpenAI rewrites an Anthropic message object into an
// OpenAI chat completion. model is the public ID the client requested.
func AnthropicResponseToOpenAI(in []byte, model string) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	if stringField(payload, "type") == "error" {
		return ErrorToOpenAI(in, http.StatusBadGateway), nil
	}

	message := map[string]any{"role": "assistant"}
	var text string
	var reasoning string
	var toolCalls []any
	if blocks, ok := payload["content"].([]any); ok {
		for _, item := range blocks {
			block, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch blockType(block) {
			case "text":
				text += stringField(block, "text")
			case "thinking":
				reasoning += stringField(block, "thinking")
			case "tool_use":
				arguments, err := json.Marshal(block["input"])
				if err != nil {
					arguments = []byte("{}")
				}
				toolCalls = append(toolCalls, map[string]any{
					"id":   stringField(block, "id"),
					"type": "function",
					"function": map[string]any{
						"name":      stringField(block, "name"),
						"arguments": string(arguments),
					},
				})
			}
		}
	}
	if text != "" {
		message["content"] = text
	} else {
		message["content"] = nil
	}
	if reasoning != "" {
		message["reasoning_content"] = reasoning
	}
	if len(toolCalls) > 0 {
		message["tool_calls"] = toolCalls
	}

	usage := openAIUsageFromAnthropic(payload["usage"])
	out := map[string]any{
		"id":      responseID(payload, "chatcmpl-"),
		"object":  "chat.completion",
		"created": 0,
		"model":   model,
		"choices": []any{map[string]any{
			"index":         0,
			"message":       message,
			"finish_reason": openAIFinishReason(stringField(payload, "stop_reason")),
			"logprobs":      nil,
		}},
		"usage": usage,
	}
	return marshalObject(out)
}

// OpenAIResponseToAnthropic rewrites an OpenAI chat completion into an
// Anthropic message. model is the public ID the client requested.
func OpenAIResponseToAnthropic(in []byte, model string) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	if _, ok := payload["error"]; ok {
		return ErrorToAnthropic(in, http.StatusBadGateway), nil
	}

	blocks := make([]any, 0, 4)
	choice := map[string]any{}
	if choices, ok := payload["choices"].([]any); ok && len(choices) > 0 {
		choice, _ = choices[0].(map[string]any)
	}
	message, _ := choice["message"].(map[string]any)
	if message == nil {
		message = map[string]any{}
	}
	if text := stringField(message, "content"); text != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": text})
	}
	if reasoning := stringField(message, "reasoning_content"); reasoning != "" {
		blocks = append(blocks, map[string]any{"type": "thinking", "thinking": reasoning})
	}
	if calls, ok := message["tool_calls"].([]any); ok {
		for _, item := range calls {
			call, ok := item.(map[string]any)
			if !ok {
				continue
			}
			function, _ := call["function"].(map[string]any)
			input := map[string]any{}
			if arguments := stringField(function, "arguments"); arguments != "" {
				if err := json.Unmarshal([]byte(arguments), &input); err != nil {
					input = map[string]any{}
				}
			}
			blocks = append(blocks, map[string]any{
				"type":  "tool_use",
				"id":    stringField(call, "id"),
				"name":  stringField(function, "name"),
				"input": input,
			})
		}
	}
	if len(blocks) == 0 {
		blocks = append(blocks, map[string]any{"type": "text", "text": ""})
	}

	out := map[string]any{
		"id":            responseID(payload, "msg_"),
		"type":          "message",
		"role":          "assistant",
		"model":         model,
		"content":       blocks,
		"stop_reason":   anthropicStopReason(stringField(choice, "finish_reason")),
		"stop_sequence": nil,
		"usage":         anthropicUsageFromOpenAI(payload["usage"]),
	}
	return marshalObject(out)
}

func responseID(payload map[string]any, prefix string) string {
	id := stringField(payload, "id")
	if id != "" {
		return id
	}
	return prefix + "gorizon"
}

func openAIUsageFromAnthropic(raw any) map[string]any {
	usage, _ := raw.(map[string]any)
	input, _ := intValue(usage["input_tokens"])
	output, _ := intValue(usage["output_tokens"])
	read, _ := intValue(usage["cache_read_input_tokens"])
	created, _ := intValue(usage["cache_creation_input_tokens"])
	prompt, completion := PromptCompletion(input, output, read, created)
	out := map[string]any{
		"prompt_tokens":     prompt,
		"completion_tokens": completion,
		"total_tokens":      prompt + completion,
	}
	if cached := read + created; cached > 0 {
		out["prompt_tokens_details"] = map[string]any{"cached_tokens": cached}
	}
	return out
}

func anthropicUsageFromOpenAI(raw any) map[string]any {
	usage, _ := raw.(map[string]any)
	prompt, _ := intValue(usage["prompt_tokens"])
	completion, _ := intValue(usage["completion_tokens"])
	out := map[string]any{
		"input_tokens":  prompt,
		"output_tokens": completion,
	}
	if details, ok := usage["prompt_tokens_details"].(map[string]any); ok {
		if cached, ok := intValue(details["cached_tokens"]); ok && cached > 0 {
			out["cache_read_input_tokens"] = cached
		}
	}
	return out
}

func openAIFinishReason(stopReason string) any {
	switch stopReason {
	case "end_turn", "stop_sequence", "pause_turn", "refusal":
		return "stop"
	case "max_tokens":
		return "length"
	case "tool_use":
		return "tool_calls"
	case "":
		return nil
	default:
		return "stop"
	}
}

func anthropicStopReason(finishReason string) string {
	switch finishReason {
	case "stop":
		return "end_turn"
	case "length":
		return "max_tokens"
	case "tool_calls", "function_call":
		return "tool_use"
	case "content_filter":
		return "end_turn"
	case "":
		return "end_turn"
	default:
		return "end_turn"
	}
}

// ErrorToOpenAI rewrites an upstream error body into the OpenAI error shape.
func ErrorToOpenAI(in []byte, status int) []byte {
	message, errType, code := errorFields(in, status)
	out := map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    errType,
			"code":    code,
		},
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return []byte(`{"error":{"message":"upstream request failed","type":"upstream_error"}}`)
	}
	return raw
}

// ErrorToAnthropic rewrites an upstream error body into the Anthropic error
// shape.
func ErrorToAnthropic(in []byte, status int) []byte {
	message, _, _ := errorFields(in, status)
	out := map[string]any{
		"type": "error",
		"error": map[string]any{
			"type":    anthropicErrorType(status),
			"message": message,
		},
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return []byte(`{"type":"error","error":{"type":"api_error","message":"upstream request failed"}}`)
	}
	return raw
}

func errorFields(in []byte, status int) (message, errType string, code any) {
	var payload map[string]any
	if err := json.Unmarshal(in, &payload); err == nil {
		if nested, ok := payload["error"].(map[string]any); ok {
			message = stringField(nested, "message")
			errType = stringField(nested, "type")
			if value, ok := nested["code"]; ok {
				code = value
			}
		}
		if message == "" {
			message = stringField(payload, "message")
		}
		if errType == "" {
			errType = stringField(payload, "type")
		}
	}
	if message == "" {
		message = http.StatusText(status)
		if message == "" {
			message = "upstream request failed"
		}
	}
	if errType == "" || errType == "error" {
		errType = openAIErrorType(status)
	}
	return message, errType, code
}

func openAIErrorType(status int) string {
	switch {
	case status == http.StatusBadRequest:
		return "invalid_request_error"
	case status == http.StatusUnauthorized:
		return "authentication_error"
	case status == http.StatusForbidden:
		return "permission_error"
	case status == http.StatusNotFound:
		return "not_found_error"
	case status == http.StatusRequestEntityTooLarge:
		return "request_too_large"
	case status == http.StatusTooManyRequests:
		return "rate_limit_error"
	case status >= 500:
		return "api_error"
	default:
		return fmt.Sprintf("http_%d", status)
	}
}

func anthropicErrorType(status int) string {
	switch {
	case status == http.StatusBadRequest:
		return "invalid_request_error"
	case status == http.StatusUnauthorized:
		return "authentication_error"
	case status == http.StatusForbidden:
		return "permission_error"
	case status == http.StatusNotFound:
		return "not_found_error"
	case status == http.StatusRequestEntityTooLarge:
		return "request_too_large"
	case status == http.StatusTooManyRequests:
		return "rate_limit_error"
	case status == 529:
		return "overloaded_error"
	case status >= 500:
		return "api_error"
	default:
		return "invalid_request_error"
	}
}
