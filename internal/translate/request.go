package translate

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
)

// OpenAIRequestToAnthropic rewrites an OpenAI Chat Completions request into an
// Anthropic Messages request. The model field passes through unchanged.
func OpenAIRequestToAnthropic(in []byte) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	if err := rejectUnsupportedOpenAI(payload); err != nil {
		return nil, err
	}

	out := map[string]any{}
	if model := stringField(payload, "model"); model != "" {
		out["model"] = model
	}

	system, messages, err := openAIMessagesToAnthropic(payload["messages"])
	if err != nil {
		return nil, err
	}
	if system != "" {
		out["system"] = system
	}
	out["messages"] = messages

	maxTokens, ok := intValue(payload["max_completion_tokens"])
	if !ok {
		maxTokens, ok = intValue(payload["max_tokens"])
	}
	if !ok || maxTokens <= 0 {
		maxTokens = DefaultMaxTokens
	}
	out["max_tokens"] = maxTokens

	copyNumber(payload, out, "temperature")
	copyNumber(payload, out, "top_p")
	if stop, ok := payload["stop"]; ok {
		if sequences := stopSequences(stop); len(sequences) > 0 {
			out["stop_sequences"] = sequences
		}
	}
	if stream, ok := boolValue(payload["stream"]); ok {
		out["stream"] = stream
	}
	if user := stringField(payload, "user"); user != "" {
		out["metadata"] = map[string]any{"user_id": user}
	}

	if tools, ok := openAIToolsToAnthropic(payload["tools"]); ok {
		out["tools"] = tools
	}
	if choice, ok, err := openAIToolChoiceToAnthropic(payload["tool_choice"]); err != nil {
		return nil, err
	} else if ok {
		out["tool_choice"] = choice
	}
	if parallel, ok := boolValue(payload["parallel_tool_calls"]); ok && !parallel {
		choice, _ := out["tool_choice"].(map[string]any)
		if choice == nil {
			choice = map[string]any{"type": "auto"}
		}
		choice["disable_parallel_tool_use"] = true
		out["tool_choice"] = choice
	}

	if effort := stringField(payload, "reasoning_effort"); effort != "" {
		if budget, ok := reasoningBudget(effort); ok {
			out["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
		}
	}
	return marshalObject(out)
}

// AnthropicRequestToOpenAI rewrites an Anthropic Messages request into an
// OpenAI Chat Completions request.
func AnthropicRequestToOpenAI(in []byte) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if model := stringField(payload, "model"); model != "" {
		out["model"] = model
	}

	messages, err := anthropicMessagesToOpenAI(payload["system"], payload["messages"])
	if err != nil {
		return nil, err
	}
	out["messages"] = messages

	copyNumber(payload, out, "max_tokens")
	copyNumber(payload, out, "temperature")
	copyNumber(payload, out, "top_p")
	if stop, ok := payload["stop_sequences"]; ok {
		if sequences := stopSequences(stop); len(sequences) > 0 {
			out["stop"] = sequences
		}
	}
	if stream, ok := boolValue(payload["stream"]); ok {
		out["stream"] = stream
	}
	if metadata, ok := payload["metadata"].(map[string]any); ok {
		if user := stringField(metadata, "user_id"); user != "" {
			out["user"] = user
		}
	}
	if tools, ok := anthropicToolsToOpenAI(payload["tools"]); ok {
		out["tools"] = tools
	}
	if choice, parallel, ok, err := anthropicToolChoiceToOpenAI(payload["tool_choice"]); err != nil {
		return nil, err
	} else if ok {
		out["tool_choice"] = choice
		if !parallel {
			out["parallel_tool_calls"] = false
		}
	}
	if thinking, ok := payload["thinking"].(map[string]any); ok && stringField(thinking, "type") == "enabled" {
		if budget, ok := intValue(thinking["budget_tokens"]); ok {
			out["reasoning_effort"] = effortForBudget(budget)
		}
	}
	return marshalObject(out)
}

func rejectUnsupportedOpenAI(payload map[string]any) error {
	if value, ok := payload["logprobs"]; ok {
		if enabled, isBool := value.(bool); !isBool || enabled {
			return &UnsupportedError{Feature: "logprobs", Reason: "logprobs is not supported by the Anthropic protocol"}
		}
	}
	if n, ok := intValue(payload["n"]); ok && n > 1 {
		return &UnsupportedError{Feature: "n", Reason: "n greater than 1 is not supported by the Anthropic protocol"}
	}
	if format, ok := payload["response_format"].(map[string]any); ok && stringField(format, "type") == "json_schema" {
		return &UnsupportedError{Feature: "response_format", Reason: "response_format json_schema is not supported by the Anthropic protocol"}
	}
	return nil
}

func openAIMessagesToAnthropic(raw any) (string, []any, error) {
	items, ok := raw.([]any)
	if !ok {
		return "", nil, &UnsupportedError{Feature: "messages", Reason: "messages must be an array"}
	}
	var system []string
	messages := make([]any, 0, len(items))
	for _, item := range items {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		role := stringField(message, "role")
		switch role {
		case "system", "developer":
			if text := textOf(message["content"]); text != "" {
				system = append(system, text)
			}
		case "user":
			blocks, err := openAIContentToAnthropic(message["content"])
			if err != nil {
				return "", nil, err
			}
			messages = appendAnthropicMessage(messages, "user", blocks)
		case "assistant":
			blocks, err := openAIContentToAnthropic(message["content"])
			if err != nil {
				return "", nil, err
			}
			blocks = append(blocks, openAIToolCallsToAnthropic(message["tool_calls"])...)
			if len(blocks) == 0 {
				blocks = []any{map[string]any{"type": "text", "text": ""}}
			}
			messages = appendAnthropicMessage(messages, "assistant", blocks)
		case "tool":
			blocks := []any{anthropicToolResult(message)}
			messages = appendAnthropicMessage(messages, "user", blocks)
		default:
			return "", nil, &UnsupportedError{Feature: "role", Reason: fmt.Sprintf("message role %q is not supported", role)}
		}
	}
	return strings.Join(system, "\n\n"), messages, nil
}

func appendAnthropicMessage(messages []any, role string, blocks []any) []any {
	if len(blocks) == 0 {
		return messages
	}
	if len(messages) > 0 {
		last, ok := messages[len(messages)-1].(map[string]any)
		if ok && stringField(last, "role") == role {
			existing, _ := last["content"].([]any)
			last["content"] = append(existing, blocks...)
			return messages
		}
	}
	return append(messages, map[string]any{"role": role, "content": blocks})
}

func openAIContentToAnthropic(content any) ([]any, error) {
	switch value := content.(type) {
	case nil:
		return nil, nil
	case string:
		if value == "" {
			return nil, nil
		}
		return []any{map[string]any{"type": "text", "text": value}}, nil
	case []any:
		blocks := make([]any, 0, len(value))
		for _, item := range value {
			part, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch blockType(part) {
			case "text", "input_text":
				if text := stringField(part, "text"); text != "" {
					blocks = append(blocks, map[string]any{"type": "text", "text": text})
				}
			case "image_url":
				image, err := openAIImageToAnthropic(part)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, image)
			}
		}
		return blocks, nil
	default:
		return nil, &UnsupportedError{Feature: "content", Reason: "message content has an unsupported shape"}
	}
}

func openAIImageToAnthropic(part map[string]any) (map[string]any, error) {
	raw := part["image_url"]
	if object, ok := raw.(map[string]any); ok {
		raw = object["url"]
	}
	location, _ := raw.(string)
	if location == "" {
		return nil, &UnsupportedError{Feature: "image_url", Reason: "image_url must carry a url"}
	}
	if strings.HasPrefix(location, "data:") {
		mediaType, data, ok := parseDataURL(location)
		if !ok {
			return nil, &UnsupportedError{Feature: "image_url", Reason: "image data url is malformed"}
		}
		return map[string]any{
			"type": "image",
			"source": map[string]any{
				"type":       "base64",
				"media_type": mediaType,
				"data":       data,
			},
		}, nil
	}
	parsed, err := url.Parse(location)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, &UnsupportedError{Feature: "image_url", Reason: "image url must be http, https or a data url"}
	}
	return map[string]any{
		"type":   "image",
		"source": map[string]any{"type": "url", "url": location},
	}, nil
}

func parseDataURL(location string) (string, string, bool) {
	const prefix = "data:"
	rest := strings.TrimPrefix(location, prefix)
	comma := strings.IndexByte(rest, ',')
	if comma < 0 {
		return "", "", false
	}
	meta, data := rest[:comma], rest[comma+1:]
	mediaType := meta
	if semi := strings.IndexByte(meta, ';'); semi >= 0 {
		mediaType = meta[:semi]
	}
	if !strings.Contains(meta, ";base64") {
		return "", "", false
	}
	if _, err := base64.StdEncoding.DecodeString(data); err != nil {
		return "", "", false
	}
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	return mediaType, data, true
}

func openAIToolCallsToAnthropic(raw any) []any {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	blocks := make([]any, 0, len(items))
	for _, item := range items {
		call, ok := item.(map[string]any)
		if !ok {
			continue
		}
		function, _ := call["function"].(map[string]any)
		name := stringField(function, "name")
		if name == "" {
			continue
		}
		input := map[string]any{}
		arguments := stringField(function, "arguments")
		if strings.TrimSpace(arguments) != "" {
			if err := json.Unmarshal([]byte(arguments), &input); err != nil {
				slog.Debug("translate: tool call arguments are not valid json", "tool", name, "error", err)
				input = map[string]any{}
			}
		}
		blocks = append(blocks, map[string]any{
			"type":  "tool_use",
			"id":    stringField(call, "id"),
			"name":  name,
			"input": input,
		})
	}
	return blocks
}

func anthropicToolResult(message map[string]any) map[string]any {
	result := map[string]any{
		"type":        "tool_result",
		"tool_use_id": stringField(message, "tool_call_id"),
	}
	switch content := message["content"].(type) {
	case string:
		result["content"] = content
	case []any:
		var parts []string
		for _, item := range content {
			part, ok := item.(map[string]any)
			if ok && stringField(part, "text") != "" {
				parts = append(parts, stringField(part, "text"))
			}
		}
		result["content"] = strings.Join(parts, "\n\n")
	}
	return result
}

func openAIToolsToAnthropic(raw any) ([]any, bool) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, false
	}
	tools := make([]any, 0, len(items))
	for _, item := range items {
		tool, ok := item.(map[string]any)
		if !ok || stringField(tool, "type") != "function" {
			continue
		}
		function, _ := tool["function"].(map[string]any)
		name := stringField(function, "name")
		if name == "" {
			continue
		}
		entry := map[string]any{"name": name}
		if description := stringField(function, "description"); description != "" {
			entry["description"] = description
		}
		if schema, ok := function["parameters"]; ok {
			entry["input_schema"] = schema
		} else {
			entry["input_schema"] = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		tools = append(tools, entry)
	}
	return tools, len(tools) > 0
}

func anthropicToolsToOpenAI(raw any) ([]any, bool) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, false
	}
	tools := make([]any, 0, len(items))
	for _, item := range items {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := stringField(tool, "name")
		if name == "" {
			continue
		}
		function := map[string]any{"name": name}
		if description := stringField(tool, "description"); description != "" {
			function["description"] = description
		}
		if schema, ok := tool["input_schema"]; ok {
			function["parameters"] = schema
		}
		tools = append(tools, map[string]any{"type": "function", "function": function})
	}
	return tools, len(tools) > 0
}

func openAIToolChoiceToAnthropic(raw any) (map[string]any, bool, error) {
	switch value := raw.(type) {
	case nil:
		return nil, false, nil
	case string:
		switch value {
		case "auto":
			return map[string]any{"type": "auto"}, true, nil
		case "none":
			return map[string]any{"type": "none"}, true, nil
		case "required":
			return map[string]any{"type": "any"}, true, nil
		default:
			return nil, false, &UnsupportedError{Feature: "tool_choice", Reason: fmt.Sprintf("tool_choice %q is not supported", value)}
		}
	case map[string]any:
		function, _ := value["function"].(map[string]any)
		name := stringField(function, "name")
		if stringField(value, "type") == "function" && name != "" {
			return map[string]any{"type": "tool", "name": name}, true, nil
		}
	}
	return nil, false, nil
}

func anthropicToolChoiceToOpenAI(raw any) (any, bool, bool, error) {
	choice, ok := raw.(map[string]any)
	if !ok {
		return nil, true, false, nil
	}
	parallel := true
	if disabled, ok := boolValue(choice["disable_parallel_tool_use"]); ok {
		parallel = !disabled
	}
	switch stringField(choice, "type") {
	case "auto":
		return "auto", parallel, true, nil
	case "none":
		return "none", parallel, true, nil
	case "any":
		return "required", parallel, true, nil
	case "tool":
		name := stringField(choice, "name")
		if name == "" {
			return nil, parallel, false, &UnsupportedError{Feature: "tool_choice", Reason: "tool_choice tool needs a name"}
		}
		return map[string]any{"type": "function", "function": map[string]any{"name": name}}, parallel, true, nil
	default:
		return nil, parallel, false, nil
	}
}

func anthropicMessagesToOpenAI(system any, raw any) ([]any, error) {
	messages := make([]any, 0, 8)
	if text := textOf(system); text != "" {
		messages = append(messages, map[string]any{"role": "system", "content": text})
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, &UnsupportedError{Feature: "messages", Reason: "messages must be an array"}
	}
	for _, item := range items {
		message, ok := item.(map[string]any)
		if !ok {
			continue
		}
		role := stringField(message, "role")
		switch role {
		case "user":
			converted, err := anthropicUserBlocksToOpenAI(message["content"])
			if err != nil {
				return nil, err
			}
			messages = append(messages, converted...)
		case "assistant":
			converted, err := anthropicAssistantBlocksToOpenAI(message["content"])
			if err != nil {
				return nil, err
			}
			messages = append(messages, converted)
		default:
			return nil, &UnsupportedError{Feature: "role", Reason: fmt.Sprintf("message role %q is not supported", role)}
		}
	}
	return messages, nil
}

func anthropicUserBlocksToOpenAI(content any) ([]any, error) {
	if text, ok := content.(string); ok {
		return []any{map[string]any{"role": "user", "content": text}}, nil
	}
	blocks, ok := content.([]any)
	if !ok {
		return nil, nil
	}
	var messages []any
	var parts []any
	flushParts := func() {
		if len(parts) > 0 {
			messages = append(messages, map[string]any{"role": "user", "content": parts})
			parts = nil
		}
	}
	for _, item := range blocks {
		block, ok := item.(map[string]any)
		if !ok {
			continue
		}
		switch blockType(block) {
		case "tool_result":
			flushParts()
			messages = append(messages, map[string]any{
				"role":         "tool",
				"tool_call_id": stringField(block, "tool_use_id"),
				"content":      toolResultText(block["content"]),
			})
		case "text":
			if text := stringField(block, "text"); text != "" {
				parts = append(parts, map[string]any{"type": "text", "text": text})
			}
		case "image":
			image, err := anthropicImageToOpenAI(block)
			if err != nil {
				return nil, err
			}
			parts = append(parts, image)
		}
	}
	flushParts()
	return messages, nil
}

func anthropicAssistantBlocksToOpenAI(content any) (map[string]any, error) {
	if text, ok := content.(string); ok {
		return map[string]any{"role": "assistant", "content": text}, nil
	}
	blocks, _ := content.([]any)
	message := map[string]any{"role": "assistant"}
	var text strings.Builder
	var toolCalls []any
	for _, item := range blocks {
		block, ok := item.(map[string]any)
		if !ok {
			continue
		}
		switch blockType(block) {
		case "text":
			text.WriteString(stringField(block, "text"))
		case "tool_use":
			input, err := json.Marshal(block["input"])
			if err != nil {
				input = []byte("{}")
			}
			toolCalls = append(toolCalls, map[string]any{
				"id":   stringField(block, "id"),
				"type": "function",
				"function": map[string]any{
					"name":      stringField(block, "name"),
					"arguments": string(input),
				},
			})
		case "thinking":
			if thinking := stringField(block, "thinking"); thinking != "" {
				message["reasoning_content"] = thinking
			}
		}
	}
	if text.Len() > 0 {
		message["content"] = text.String()
	} else if len(toolCalls) == 0 {
		message["content"] = ""
	}
	if len(toolCalls) > 0 {
		message["tool_calls"] = toolCalls
	}
	return message, nil
}

func anthropicImageToOpenAI(block map[string]any) (map[string]any, error) {
	source, _ := block["source"].(map[string]any)
	switch stringField(source, "type") {
	case "base64":
		mediaType := stringField(source, "media_type")
		data := stringField(source, "data")
		if mediaType == "" || data == "" {
			return nil, &UnsupportedError{Feature: "image", Reason: "base64 image source is incomplete"}
		}
		return map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": "data:" + mediaType + ";base64," + data},
		}, nil
	case "url":
		location := stringField(source, "url")
		if location == "" {
			return nil, &UnsupportedError{Feature: "image", Reason: "image url source is empty"}
		}
		return map[string]any{
			"type":      "image_url",
			"image_url": map[string]any{"url": location},
		}, nil
	default:
		return nil, &UnsupportedError{Feature: "image", Reason: "image source type is not supported"}
	}
}

func toolResultText(content any) string {
	switch value := content.(type) {
	case string:
		return value
	case []any:
		return textOf(value)
	default:
		raw, err := json.Marshal(value)
		if err != nil {
			return ""
		}
		return string(raw)
	}
}

func stopSequences(value any) []string {
	switch stop := value.(type) {
	case string:
		if stop != "" {
			return []string{stop}
		}
	case []any:
		sequences := make([]string, 0, len(stop))
		for _, item := range stop {
			if text, ok := item.(string); ok && text != "" {
				sequences = append(sequences, text)
			}
		}
		return sequences
	}
	return nil
}

func copyNumber(src, dst map[string]any, key string) {
	if value, ok := src[key]; ok {
		if _, ok := floatValue(value); ok {
			dst[key] = value
		}
	}
}

func reasoningBudget(effort string) (int64, bool) {
	switch strings.ToLower(effort) {
	case "minimal", "low":
		return 1024, true
	case "medium":
		return 4096, true
	case "high":
		return 16384, true
	default:
		return 0, false
	}
}

func effortForBudget(budget int64) string {
	switch {
	case budget <= 2048:
		return "low"
	case budget <= 8192:
		return "medium"
	default:
		return "high"
	}
}
