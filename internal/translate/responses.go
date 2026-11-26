package translate

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// ResponsesRequestToOpenAI rewrites a minimal OpenAI Responses request into a
// Chat Completions request. Stateful and built-in tool features are rejected
// because the router keeps no conversation state.
func ResponsesRequestToOpenAI(in []byte) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	if previous := stringField(payload, "previous_response_id"); previous != "" {
		return nil, &UnsupportedError{Feature: "previous_response_id", Reason: "previous_response_id is not supported: the router is stateless"}
	}
	if store, ok := boolValue(payload["store"]); ok && store {
		return nil, &UnsupportedError{Feature: "store", Reason: "store is not supported: the router is stateless"}
	}
	if text, ok := payload["text"].(map[string]any); ok {
		if format, ok := text["format"].(map[string]any); ok && stringField(format, "type") == "json_schema" {
			return nil, &UnsupportedError{Feature: "text.format", Reason: "text.format json_schema is not supported"}
		}
	}
	tools, err := responsesToolsToOpenAI(payload["tools"])
	if err != nil {
		return nil, err
	}

	out := map[string]any{}
	if model := stringField(payload, "model"); model != "" {
		out["model"] = model
	}
	messages := make([]any, 0, 8)
	if instructions := stringField(payload, "instructions"); instructions != "" {
		messages = append(messages, map[string]any{"role": "system", "content": instructions})
	}
	converted, err := responsesInputToMessages(payload["input"])
	if err != nil {
		return nil, err
	}
	messages = append(messages, converted...)
	out["messages"] = messages

	if tools != nil {
		out["tools"] = tools
	}
	if choice, ok, err := responsesToolChoiceToOpenAI(payload["tool_choice"]); err != nil {
		return nil, err
	} else if ok {
		out["tool_choice"] = choice
	}
	if parallel, ok := boolValue(payload["parallel_tool_calls"]); ok {
		out["parallel_tool_calls"] = parallel
	}
	if maxTokens, ok := intValue(payload["max_output_tokens"]); ok && maxTokens > 0 {
		out["max_tokens"] = maxTokens
	}
	copyNumber(payload, out, "temperature")
	copyNumber(payload, out, "top_p")
	if stream, ok := boolValue(payload["stream"]); ok {
		out["stream"] = stream
	}
	if user := stringField(payload, "user"); user != "" {
		out["user"] = user
	}
	if reasoning, ok := payload["reasoning"].(map[string]any); ok {
		if effort := stringField(reasoning, "effort"); effort != "" {
			out["reasoning_effort"] = effort
		}
	}
	return marshalObject(out)
}

func responsesInputToMessages(raw any) ([]any, error) {
	switch input := raw.(type) {
	case nil:
		return nil, nil
	case string:
		if input == "" {
			return nil, nil
		}
		return []any{map[string]any{"role": "user", "content": input}}, nil
	case []any:
		messages := make([]any, 0, len(input))
		for _, item := range input {
			entry, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch stringField(entry, "type") {
			case "message", "":
				message, err := responsesMessageToOpenAI(entry)
				if err != nil {
					return nil, err
				}
				messages = append(messages, message)
			case "function_call":
				call := map[string]any{
					"id":   stringField(entry, "call_id"),
					"type": "function",
					"function": map[string]any{
						"name":      stringField(entry, "name"),
						"arguments": stringField(entry, "arguments"),
					},
				}
				if len(messages) > 0 {
					last, ok := messages[len(messages)-1].(map[string]any)
					if ok && stringField(last, "role") == "assistant" {
						calls, _ := last["tool_calls"].([]any)
						last["tool_calls"] = append(calls, call)
						continue
					}
				}
				messages = append(messages, map[string]any{"role": "assistant", "tool_calls": []any{call}})
			case "function_call_output":
				messages = append(messages, map[string]any{
					"role":         "tool",
					"tool_call_id": stringField(entry, "call_id"),
					"content":      toolResultText(entry["output"]),
				})
			default:
				return nil, &UnsupportedError{Feature: "input", Reason: fmt.Sprintf("input item %q is not supported", stringField(entry, "type"))}
			}
		}
		return messages, nil
	default:
		return nil, &UnsupportedError{Feature: "input", Reason: "input must be a string or an array"}
	}
}

func responsesMessageToOpenAI(entry map[string]any) (map[string]any, error) {
	role := stringField(entry, "role")
	if role == "" {
		role = "user"
	}
	content, err := responsesContentToOpenAI(entry["content"])
	if err != nil {
		return nil, err
	}
	return map[string]any{"role": role, "content": content}, nil
}

func responsesContentToOpenAI(raw any) (any, error) {
	switch content := raw.(type) {
	case nil:
		return "", nil
	case string:
		return content, nil
	case []any:
		var text strings.Builder
		parts := make([]any, 0, len(content))
		hasImage := false
		for _, item := range content {
			part, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch stringField(part, "type") {
			case "input_text", "output_text", "text":
				value := stringField(part, "text")
				if text.Len() > 0 {
					text.WriteString("\n\n")
				}
				text.WriteString(value)
				parts = append(parts, map[string]any{"type": "text", "text": value})
			case "input_image":
				hasImage = true
				location := stringField(part, "image_url")
				if location == "" {
					if image, ok := part["image_url"].(map[string]any); ok {
						location = stringField(image, "url")
					}
				}
				parts = append(parts, map[string]any{
					"type":      "image_url",
					"image_url": map[string]any{"url": location},
				})
			default:
				return nil, &UnsupportedError{Feature: "input.content", Reason: fmt.Sprintf("content part %q is not supported", stringField(part, "type"))}
			}
		}
		if hasImage {
			return parts, nil
		}
		return text.String(), nil
	default:
		return nil, &UnsupportedError{Feature: "input.content", Reason: "content has an unsupported shape"}
	}
}

func responsesToolsToOpenAI(raw any) ([]any, error) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, nil
	}
	tools := make([]any, 0, len(items))
	for _, item := range items {
		tool, ok := item.(map[string]any)
		if !ok {
			continue
		}
		kind := stringField(tool, "type")
		if kind != "function" {
			return nil, &UnsupportedError{Feature: "tools", Reason: fmt.Sprintf("built-in tool %q is not supported", kind)}
		}
		function := map[string]any{"name": stringField(tool, "name")}
		if description := stringField(tool, "description"); description != "" {
			function["description"] = description
		}
		if parameters, ok := tool["parameters"]; ok {
			function["parameters"] = parameters
		}
		tools = append(tools, map[string]any{"type": "function", "function": function})
	}
	return tools, nil
}

func responsesToolChoiceToOpenAI(raw any) (any, bool, error) {
	switch choice := raw.(type) {
	case nil:
		return nil, false, nil
	case string:
		switch choice {
		case "auto", "none", "required":
			return choice, true, nil
		default:
			return nil, false, &UnsupportedError{Feature: "tool_choice", Reason: fmt.Sprintf("tool_choice %q is not supported", choice)}
		}
	case map[string]any:
		if stringField(choice, "type") == "function" {
			name := stringField(choice, "name")
			if name == "" {
				return nil, false, &UnsupportedError{Feature: "tool_choice", Reason: "tool_choice function needs a name"}
			}
			return map[string]any{"type": "function", "function": map[string]any{"name": name}}, true, nil
		}
	}
	return nil, false, nil
}

// OpenAIResponseToResponses wraps a Chat Completions response in the Responses
// object shape.
func OpenAIResponseToResponses(in []byte, model string) ([]byte, error) {
	payload, err := decodeObject(in)
	if err != nil {
		return nil, err
	}
	if _, ok := payload["error"]; ok {
		return ErrorToOpenAI(in, 502), nil
	}
	choice := map[string]any{}
	if choices, ok := payload["choices"].([]any); ok && len(choices) > 0 {
		choice, _ = choices[0].(map[string]any)
	}
	message, _ := choice["message"].(map[string]any)
	output := make([]any, 0, 4)
	if text := stringField(message, "content"); text != "" {
		output = append(output, responsesMessageItem("msg_gorizon", text))
	}
	if calls, ok := message["tool_calls"].([]any); ok {
		for _, item := range calls {
			call, ok := item.(map[string]any)
			if !ok {
				continue
			}
			function, _ := call["function"].(map[string]any)
			output = append(output, map[string]any{
				"id":        "fc_" + stringField(call, "id"),
				"type":      "function_call",
				"status":    "completed",
				"call_id":   stringField(call, "id"),
				"name":      stringField(function, "name"),
				"arguments": stringField(function, "arguments"),
			})
		}
	}
	if len(output) == 0 {
		output = append(output, responsesMessageItem("msg_gorizon", ""))
	}
	status := "completed"
	details := any(nil)
	if stringField(choice, "finish_reason") == "length" {
		status = "incomplete"
		details = map[string]any{"reason": "max_output_tokens"}
	}
	out := responsesObject(responsesID(payload), model, status, output, openAIResponsesUsage(payload["usage"]))
	out["incomplete_details"] = details
	return marshalObject(out)
}

func responsesID(payload map[string]any) string {
	id := stringField(payload, "id")
	if id == "" {
		return "resp_gorizon"
	}
	if strings.HasPrefix(id, "resp_") {
		return id
	}
	return "resp_" + id
}

func responsesMessageItem(id, text string) map[string]any {
	return map[string]any{
		"id":     id,
		"type":   "message",
		"status": "completed",
		"role":   "assistant",
		"content": []any{map[string]any{
			"type":        "output_text",
			"text":        text,
			"annotations": []any{},
		}},
	}
}

func responsesObject(id, model, status string, output []any, usage map[string]any) map[string]any {
	if id == "" || id == "resp_" {
		id = "resp_gorizon"
	}
	return map[string]any{
		"id":                   id,
		"object":               "response",
		"created_at":           0,
		"status":               status,
		"model":                model,
		"output":               output,
		"usage":                usage,
		"error":                nil,
		"incomplete_details":   nil,
		"instructions":         nil,
		"metadata":             map[string]any{},
		"parallel_tool_calls":  true,
		"previous_response_id": nil,
		"reasoning":            map[string]any{"effort": nil, "summary": nil},
		"store":                false,
		"temperature":          1.0,
		"text":                 map[string]any{"format": map[string]any{"type": "text"}},
		"tool_choice":          "auto",
		"tools":                []any{},
		"top_p":                1.0,
		"truncation":           "disabled",
		"user":                 nil,
	}
}

func openAIResponsesUsage(raw any) map[string]any {
	usage, _ := raw.(map[string]any)
	input, _ := intValue(usage["prompt_tokens"])
	output, _ := intValue(usage["completion_tokens"])
	return map[string]any{
		"input_tokens":          input,
		"output_tokens":         output,
		"total_tokens":          input + output,
		"input_tokens_details":  map[string]any{"cached_tokens": 0},
		"output_tokens_details": map[string]any{"reasoning_tokens": 0},
	}
}

// OpenAIToResponsesStream turns OpenAI chat.completion.chunk events into
// Responses API SSE events.
type OpenAIToResponsesStream struct {
	streamBase
	started      bool
	nextOutput   int
	text         *responsesStreamText
	tools        map[int64]*responsesStreamTool
	toolOrder    []int64
	finishReason string
	completed    bool
}

type responsesStreamText struct {
	index int
	id    string
	text  strings.Builder
}

type responsesStreamTool struct {
	index   int
	id      string
	callID  string
	name    string
	args    strings.Builder
	started bool
}

// NewOpenAIToResponsesStream returns a translator writing Responses SSE frames.
func NewOpenAIToResponsesStream(w io.Writer, model string) StreamTranslator {
	return &OpenAIToResponsesStream{
		streamBase: streamBase{w: w, model: model},
		tools:      map[int64]*responsesStreamTool{},
	}
}

func (s *OpenAIToResponsesStream) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, fmt.Errorf("translate: stream is closed")
	}
	events, err := s.parser.feed(p)
	if err != nil {
		return len(p), err
	}
	for _, event := range events {
		if handleErr := s.handle(event); handleErr != nil {
			return len(p), handleErr
		}
	}
	return len(p), nil
}

func (s *OpenAIToResponsesStream) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	for _, event := range s.parser.flush() {
		if err := s.handle(event); err != nil {
			return err
		}
	}
	return s.finalize()
}

func (s *OpenAIToResponsesStream) handle(event sseEvent) error {
	data := strings.TrimSpace(event.data)
	if data == "" {
		return nil
	}
	if data == "[DONE]" {
		return s.finalize()
	}
	payload, ok := parseEventData(data)
	if !ok {
		return nil
	}
	if _, ok := payload["error"]; ok {
		return s.emitError(payload)
	}
	if !s.started {
		if err := s.start(payload); err != nil {
			return err
		}
	}
	if id := stringField(payload, "id"); id != "" && s.id == "" {
		s.id = id
	}
	if usage, ok := payload["usage"].(map[string]any); ok {
		prompt, _ := intValue(usage["prompt_tokens"])
		completion, _ := intValue(usage["completion_tokens"])
		if prompt > s.prompt {
			s.prompt = prompt
		}
		if completion > s.completion {
			s.completion = completion
		}
	}
	choices, _ := payload["choices"].([]any)
	if len(choices) == 0 {
		return nil
	}
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	if text, ok := delta["content"].(string); ok && text != "" {
		if err := s.emitTextDelta(text); err != nil {
			return err
		}
	}
	if calls, ok := delta["tool_calls"].([]any); ok {
		for _, item := range calls {
			call, ok := item.(map[string]any)
			if !ok {
				continue
			}
			toolIndex, _ := intValue(call["index"])
			function, _ := call["function"].(map[string]any)
			if err := s.emitToolDelta(toolIndex, call, function); err != nil {
				return err
			}
		}
	}
	if finish := stringField(choice, "finish_reason"); finish != "" {
		s.finishReason = finish
	}
	return nil
}

func (s *OpenAIToResponsesStream) start(payload map[string]any) error {
	s.started = true
	if id := stringField(payload, "id"); id != "" {
		s.id = id
	}
	response := responsesObject(s.responseID(), s.model, "in_progress", []any{}, nil)
	return s.emit("response.created", map[string]any{
		"type":     "response.created",
		"response": response,
	})
}

func (s *OpenAIToResponsesStream) responseID() string {
	id := s.id
	if id == "" {
		id = "gorizon"
	}
	return "resp_" + id
}

func (s *OpenAIToResponsesStream) itemID(prefix, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = fmt.Sprintf("%d", s.nextOutput)
	}
	return prefix + raw
}

func (s *OpenAIToResponsesStream) emitTextDelta(text string) error {
	if s.text == nil {
		s.text = &responsesStreamText{index: s.nextOutput, id: s.itemID("msg_", s.id)}
		s.nextOutput++
		if err := s.emit("response.output_item.added", map[string]any{
			"type":         "response.output_item.added",
			"output_index": s.text.index,
			"item": map[string]any{
				"id":      s.text.id,
				"type":    "message",
				"status":  "in_progress",
				"role":    "assistant",
				"content": []any{},
			},
		}); err != nil {
			return err
		}
	}
	s.text.text.WriteString(text)
	return s.emit("response.output_text.delta", map[string]any{
		"type":          "response.output_text.delta",
		"item_id":       s.text.id,
		"output_index":  s.text.index,
		"content_index": 0,
		"delta":         text,
	})
}

func (s *OpenAIToResponsesStream) emitToolDelta(index int64, call, function map[string]any) error {
	tool := s.tools[index]
	if tool == nil {
		callID := stringField(call, "id")
		if callID == "" {
			callID = fmt.Sprintf("call_%d", index)
		}
		tool = &responsesStreamTool{
			index:  s.nextOutput,
			id:     "fc_" + callID,
			callID: callID,
			name:   stringField(function, "name"),
		}
		s.nextOutput++
		s.tools[index] = tool
		s.toolOrder = append(s.toolOrder, index)
		if err := s.emit("response.output_item.added", map[string]any{
			"type":         "response.output_item.added",
			"output_index": tool.index,
			"item": map[string]any{
				"id":        tool.id,
				"type":      "function_call",
				"status":    "in_progress",
				"call_id":   tool.callID,
				"name":      tool.name,
				"arguments": "",
			},
		}); err != nil {
			return err
		}
	}
	arguments := stringField(function, "arguments")
	if arguments == "" {
		return nil
	}
	tool.args.WriteString(arguments)
	return s.emit("response.function_call_arguments.delta", map[string]any{
		"type":         "response.function_call_arguments.delta",
		"item_id":      tool.id,
		"output_index": tool.index,
		"delta":        arguments,
	})
}

func (s *OpenAIToResponsesStream) finalize() error {
	if s.completed {
		return nil
	}
	if !s.started {
		if err := s.start(nil); err != nil {
			return err
		}
	}
	s.completed = true
	type outputEntry struct {
		index int
		item  map[string]any
	}
	entries := make([]outputEntry, 0, len(s.tools)+1)
	if s.text != nil {
		text := s.text.text.String()
		if err := s.emit("response.output_text.done", map[string]any{
			"type":          "response.output_text.done",
			"item_id":       s.text.id,
			"output_index":  s.text.index,
			"content_index": 0,
			"text":          text,
		}); err != nil {
			return err
		}
		entries = append(entries, outputEntry{index: s.text.index, item: responsesMessageItem(s.text.id, text)})
	}
	for _, index := range s.toolOrder {
		tool := s.tools[index]
		if tool == nil {
			continue
		}
		entries = append(entries, outputEntry{index: tool.index, item: map[string]any{
			"id":        tool.id,
			"type":      "function_call",
			"status":    "completed",
			"call_id":   tool.callID,
			"name":      tool.name,
			"arguments": tool.args.String(),
		}})
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].index < entries[j].index })
	output := make([]any, 0, len(entries))
	for _, entry := range entries {
		output = append(output, entry.item)
		if err := s.emit("response.output_item.done", map[string]any{
			"type":         "response.output_item.done",
			"output_index": entry.index,
			"item":         entry.item,
		}); err != nil {
			return err
		}
	}
	status := "completed"
	details := any(nil)
	if s.finishReason == "length" {
		status = "incomplete"
		details = map[string]any{"reason": "max_output_tokens"}
	}
	response := responsesObject(s.responseID(), s.model, status, output, map[string]any{
		"input_tokens":          s.prompt,
		"output_tokens":         s.completion,
		"total_tokens":          s.prompt + s.completion,
		"input_tokens_details":  map[string]any{"cached_tokens": 0},
		"output_tokens_details": map[string]any{"reasoning_tokens": 0},
	})
	response["incomplete_details"] = details
	return s.emit("response.completed", map[string]any{
		"type":     "response.completed",
		"response": response,
	})
}

// Error reports an interrupted upstream stream as a Responses error event.
func (s *OpenAIToResponsesStream) Error(message string) error {
	return s.emitError(map[string]any{"error": map[string]any{"message": message}})
}

func (s *OpenAIToResponsesStream) emitError(payload map[string]any) error {
	message := "upstream stream error"
	if nested, ok := payload["error"].(map[string]any); ok {
		if text := stringField(nested, "message"); text != "" {
			message = text
		}
	}
	s.completed = true
	return s.emit("error", map[string]any{
		"type":  "error",
		"error": map[string]any{"type": "api_error", "message": message},
	})
}
