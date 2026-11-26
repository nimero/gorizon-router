package translate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// StreamTranslator converts an upstream SSE stream into the client protocol.
// Write accepts arbitrary byte chunks. Close emits the terminating events that
// the upstream omitted and is idempotent.
type StreamTranslator interface {
	Write(p []byte) (int, error)
	Close() error
	Usage() (prompt, completion int64)
	// Error reports an upstream stream that died mid-flight in the client's
	// wire format.
	Error(message string) error
}

const maxSSEEventBytes = 1 << 20

type sseEvent struct {
	name string
	data string
}

// sseParser accumulates lines and emits complete events. It keeps at most one
// incomplete line, so a stream cannot grow the buffer without bound.
type sseParser struct {
	pending []byte
	event   string
	data    []string
}

func (p *sseParser) feed(chunk []byte) ([]sseEvent, error) {
	p.pending = append(p.pending, chunk...)
	var events []sseEvent
	for {
		index := bytes.IndexByte(p.pending, '\n')
		if index < 0 {
			break
		}
		line := strings.TrimSuffix(string(p.pending[:index]), "\r")
		p.pending = p.pending[index+1:]
		if line == "" {
			if len(p.data) > 0 || p.event != "" {
				events = append(events, sseEvent{name: p.event, data: strings.Join(p.data, "\n")})
			}
			p.event, p.data = "", nil
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, found := strings.Cut(line, ":")
		if !found {
			value = ""
		}
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			p.event = value
		case "data":
			p.data = append(p.data, value)
		}
	}
	if len(p.pending) > maxSSEEventBytes {
		p.pending = nil
		return events, fmt.Errorf("translate: sse event exceeds %d bytes", maxSSEEventBytes)
	}
	return events, nil
}

func (p *sseParser) flush() []sseEvent {
	events, _ := p.feed([]byte("\n\n"))
	return events
}

// Chain connects two translators: build receives a writer that feeds next, so
// the first translator's output becomes the second one's input. Usage and
// Close follow the outer translator.
func Chain(next StreamTranslator, build func(io.Writer) StreamTranslator) StreamTranslator {
	first := build(chainWriter{next: next})
	return &chainedStream{first: first, second: next}
}

type chainWriter struct {
	next StreamTranslator
}

func (w chainWriter) Write(p []byte) (int, error) {
	if _, err := w.next.Write(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

type chainedStream struct {
	first  StreamTranslator
	second StreamTranslator
}

func (c *chainedStream) Write(p []byte) (int, error) { return c.first.Write(p) }

func (c *chainedStream) Close() error {
	firstErr := c.first.Close()
	secondErr := c.second.Close()
	if firstErr != nil {
		return firstErr
	}
	return secondErr
}

func (c *chainedStream) Usage() (int64, int64) { return c.second.Usage() }

// Error goes through the first translator so its frames reach the second one,
// which owns the client connection.
func (c *chainedStream) Error(message string) error { return c.first.Error(message) }

type streamBase struct {
	mu         sync.Mutex
	w          io.Writer
	model      string
	parser     sseParser
	prompt     int64
	completion int64
	closed     bool
	finished   bool
	id         string
}

func (s *streamBase) Usage() (int64, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prompt, s.completion
}

func (s *streamBase) emit(event string, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("translate: encode stream event: %w", err)
	}
	if event == "" {
		_, err = fmt.Fprintf(s.w, "data: %s\n\n", raw)
	} else {
		_, err = fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", event, raw)
	}
	if err != nil {
		return fmt.Errorf("translate: write stream event: %w", err)
	}
	return nil
}

func (s *streamBase) writeDone() error {
	if _, err := io.WriteString(s.w, "data: [DONE]\n\n"); err != nil {
		return fmt.Errorf("translate: write stream terminator: %w", err)
	}
	return nil
}

// AnthropicToOpenAIStream turns Anthropic Messages SSE events into OpenAI
// chat.completion.chunk events.
type AnthropicToOpenAIStream struct {
	streamBase
	includeUsage bool
	started      bool
	toolIndex    map[int64]int64
	toolCount    int64
}

// NewAnthropicToOpenAIStream returns a translator writing OpenAI SSE frames.
func NewAnthropicToOpenAIStream(w io.Writer, model string) StreamTranslator {
	return &AnthropicToOpenAIStream{
		streamBase: streamBase{w: w, model: model},
		toolIndex:  map[int64]int64{},
	}
}

// SetIncludeUsage appends a final usage chunk, as OpenAI does when the client
// asks for stream_options.include_usage.
func (s *AnthropicToOpenAIStream) SetIncludeUsage(include bool) { s.includeUsage = include }

func (s *AnthropicToOpenAIStream) Write(p []byte) (int, error) {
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

func (s *AnthropicToOpenAIStream) Close() error {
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
	if s.finished {
		return nil
	}
	s.finished = true
	if err := s.ensureStarted(); err != nil {
		return err
	}
	if err := s.emitChunk(map[string]any{}, "stop"); err != nil {
		return err
	}
	if err := s.emitUsage(); err != nil {
		return err
	}
	return s.writeDone()
}

func (s *AnthropicToOpenAIStream) handle(event sseEvent) error {
	payload, ok := parseEventData(event.data)
	if !ok {
		return nil
	}
	name := event.name
	if name == "" {
		name = stringField(payload, "type")
	}
	switch name {
	case "message_start":
		if message, ok := payload["message"].(map[string]any); ok {
			s.id = stringField(message, "id")
			s.addUsage(message["usage"])
		}
		return s.ensureStarted()
	case "content_block_start":
		index, _ := intValue(payload["index"])
		block, _ := payload["content_block"].(map[string]any)
		if stringField(block, "type") != "tool_use" {
			return nil
		}
		s.toolIndex[index] = s.toolCount
		s.toolCount++
		return s.emitChunk(map[string]any{
			"tool_calls": []any{map[string]any{
				"index": s.toolIndex[index],
				"id":    stringField(block, "id"),
				"type":  "function",
				"function": map[string]any{
					"name":      stringField(block, "name"),
					"arguments": "",
				},
			}},
		}, nil)
	case "content_block_delta":
		index, _ := intValue(payload["index"])
		delta, _ := payload["delta"].(map[string]any)
		switch stringField(delta, "type") {
		case "text_delta":
			return s.emitChunk(map[string]any{"content": stringField(delta, "text")}, nil)
		case "thinking_delta":
			return s.emitChunk(map[string]any{"reasoning_content": stringField(delta, "thinking")}, nil)
		case "input_json_delta":
			tool, ok := s.toolIndex[index]
			if !ok {
				return nil
			}
			return s.emitChunk(map[string]any{
				"tool_calls": []any{map[string]any{
					"index":    tool,
					"function": map[string]any{"arguments": stringField(delta, "partial_json")},
				}},
			}, nil)
		}
		return nil
	case "message_delta":
		s.addUsage(payload["usage"])
		stopReason := ""
		if delta, ok := payload["delta"].(map[string]any); ok {
			stopReason = stringField(delta, "stop_reason")
		}
		if err := s.ensureStarted(); err != nil {
			return err
		}
		if err := s.emitChunk(map[string]any{}, openAIFinishReason(stopReason)); err != nil {
			return err
		}
		return s.emitUsage()
	case "message_stop":
		if err := s.ensureStarted(); err != nil {
			return err
		}
		s.finished = true
		return s.writeDone()
	case "error":
		if err := s.emitError(payload); err != nil {
			return err
		}
		s.finished = true
		return s.writeDone()
	default:
		return nil
	}
}

func (s *AnthropicToOpenAIStream) ensureStarted() error {
	if s.started {
		return nil
	}
	s.started = true
	return s.emitChunk(map[string]any{"role": "assistant", "content": ""}, nil)
}

func (s *AnthropicToOpenAIStream) emitChunk(delta map[string]any, finish any) error {
	id := s.id
	if id == "" {
		id = "chatcmpl-gorizon"
	}
	return s.emit("", map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": 0,
		"model":   s.model,
		"choices": []any{map[string]any{
			"index":         0,
			"delta":         delta,
			"finish_reason": finish,
		}},
	})
}

func (s *AnthropicToOpenAIStream) emitUsage() error {
	if !s.includeUsage {
		return nil
	}
	id := s.id
	if id == "" {
		id = "chatcmpl-gorizon"
	}
	return s.emit("", map[string]any{
		"id":      id,
		"object":  "chat.completion.chunk",
		"created": 0,
		"model":   s.model,
		"choices": []any{},
		"usage": map[string]any{
			"prompt_tokens":     s.prompt,
			"completion_tokens": s.completion,
			"total_tokens":      s.prompt + s.completion,
		},
	})
}

func (s *AnthropicToOpenAIStream) addUsage(raw any) {
	usage, ok := raw.(map[string]any)
	if !ok {
		return
	}
	input, _ := intValue(usage["input_tokens"])
	output, _ := intValue(usage["output_tokens"])
	read, _ := intValue(usage["cache_read_input_tokens"])
	created, _ := intValue(usage["cache_creation_input_tokens"])
	prompt, completion := PromptCompletion(input, output, read, created)
	if prompt > s.prompt {
		s.prompt = prompt
	}
	if completion > s.completion {
		s.completion = completion
	}
}

// Error reports an interrupted upstream stream as an OpenAI error frame.
func (s *AnthropicToOpenAIStream) Error(message string) error {
	return s.emitError(map[string]any{"error": map[string]any{"message": message}})
}

func (s *AnthropicToOpenAIStream) emitError(payload map[string]any) error {
	message := "upstream stream error"
	if nested, ok := payload["error"].(map[string]any); ok {
		if text := stringField(nested, "message"); text != "" {
			message = text
		}
	}
	return s.emit("", map[string]any{
		"error": map[string]any{
			"message": message,
			"type":    "upstream_error",
			"code":    "upstream_stream_error",
		},
	})
}

// OpenAIToAnthropicStream turns OpenAI chat.completion.chunk events into the
// Anthropic Messages SSE sequence.
type OpenAIToAnthropicStream struct {
	streamBase
	started       bool
	nextBlock     int
	textBlock     int
	thinkingBlock int
	toolBlocks    map[int64]int
	stopReason    string
	sawFinish     bool
}

// NewOpenAIToAnthropicStream returns a translator writing Anthropic SSE frames.
func NewOpenAIToAnthropicStream(w io.Writer, model string) StreamTranslator {
	return &OpenAIToAnthropicStream{
		streamBase:    streamBase{w: w, model: model},
		textBlock:     -1,
		thinkingBlock: -1,
		toolBlocks:    map[int64]int{},
	}
}

func (s *OpenAIToAnthropicStream) Write(p []byte) (int, error) {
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

func (s *OpenAIToAnthropicStream) Close() error {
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
	if s.finished {
		return nil
	}
	return s.finishStream()
}

func (s *OpenAIToAnthropicStream) handle(event sseEvent) error {
	data := strings.TrimSpace(event.data)
	if data == "" {
		return nil
	}
	if data == "[DONE]" {
		if err := s.finishStream(); err != nil {
			return err
		}
		return nil
	}
	payload, ok := parseEventData(data)
	if !ok {
		return nil
	}
	if _, ok := payload["error"]; ok {
		if err := s.emitError(payload); err != nil {
			return err
		}
		s.finished = true
		return nil
	}
	if !s.started {
		if err := s.startMessage(payload); err != nil {
			return err
		}
	}
	if id := stringField(payload, "id"); id != "" && s.id == "" {
		s.id = id
	}
	if usage, ok := payload["usage"].(map[string]any); ok {
		s.addUsage(usage)
	}

	choices, _ := payload["choices"].([]any)
	if len(choices) == 0 {
		return nil
	}
	choice, _ := choices[0].(map[string]any)
	delta, _ := choice["delta"].(map[string]any)
	if text, ok := delta["content"].(string); ok {
		if err := s.startTextBlock(); err != nil {
			return err
		}
		if text != "" {
			if err := s.emitDelta(s.textBlock, map[string]any{"type": "text_delta", "text": text}); err != nil {
				return err
			}
		}
	}
	if reasoning, ok := delta["reasoning_content"].(string); ok {
		if err := s.startThinkingBlock(); err != nil {
			return err
		}
		if reasoning != "" {
			if err := s.emitDelta(s.thinkingBlock, map[string]any{"type": "thinking_delta", "thinking": reasoning}); err != nil {
				return err
			}
		}
	}
	if calls, ok := delta["tool_calls"].([]any); ok {
		for _, item := range calls {
			call, ok := item.(map[string]any)
			if !ok {
				continue
			}
			index, _ := intValue(call["index"])
			function, _ := call["function"].(map[string]any)
			block, exists := s.toolBlocks[index]
			if !exists {
				if err := s.startToolBlock(index, call, function); err != nil {
					return err
				}
				block = s.toolBlocks[index]
			}
			if arguments := stringField(function, "arguments"); arguments != "" {
				if err := s.emitDelta(block, map[string]any{"type": "input_json_delta", "partial_json": arguments}); err != nil {
					return err
				}
			}
		}
	}
	if finish := stringField(choice, "finish_reason"); finish != "" {
		s.stopReason = anthropicStopReason(finish)
		s.sawFinish = true
	}
	return nil
}

func (s *OpenAIToAnthropicStream) startMessage(payload map[string]any) error {
	s.started = true
	if id := stringField(payload, "id"); id != "" {
		s.id = id
	}
	id := s.id
	if id == "" {
		id = "msg_gorizon"
	}
	return s.emit("message_start", map[string]any{
		"type": "message_start",
		"message": map[string]any{
			"id":            id,
			"type":          "message",
			"role":          "assistant",
			"model":         s.model,
			"content":       []any{},
			"stop_reason":   nil,
			"stop_sequence": nil,
			"usage":         map[string]any{"input_tokens": 0, "output_tokens": 0},
		},
	})
}

func (s *OpenAIToAnthropicStream) startTextBlock() error {
	if s.textBlock >= 0 {
		return nil
	}
	s.textBlock = s.nextBlock
	s.nextBlock++
	return s.emit("content_block_start", map[string]any{
		"type":          "content_block_start",
		"index":         s.textBlock,
		"content_block": map[string]any{"type": "text", "text": ""},
	})
}

func (s *OpenAIToAnthropicStream) startThinkingBlock() error {
	if s.thinkingBlock >= 0 {
		return nil
	}
	s.thinkingBlock = s.nextBlock
	s.nextBlock++
	return s.emit("content_block_start", map[string]any{
		"type":          "content_block_start",
		"index":         s.thinkingBlock,
		"content_block": map[string]any{"type": "thinking", "thinking": ""},
	})
}

func (s *OpenAIToAnthropicStream) startToolBlock(index int64, call, function map[string]any) error {
	if _, exists := s.toolBlocks[index]; exists {
		return nil
	}
	block := s.nextBlock
	s.nextBlock++
	s.toolBlocks[index] = block
	return s.emit("content_block_start", map[string]any{
		"type":  "content_block_start",
		"index": block,
		"content_block": map[string]any{
			"type":  "tool_use",
			"id":    stringField(call, "id"),
			"name":  stringField(function, "name"),
			"input": map[string]any{},
		},
	})
}

func (s *OpenAIToAnthropicStream) emitDelta(index int, delta map[string]any) error {
	return s.emit("content_block_delta", map[string]any{
		"type":  "content_block_delta",
		"index": index,
		"delta": delta,
	})
}

func (s *OpenAIToAnthropicStream) finishStream() error {
	if s.finished {
		return nil
	}
	s.finished = true
	if !s.started {
		if err := s.startMessage(nil); err != nil {
			return err
		}
	}
	blocks := make([]int, 0, len(s.toolBlocks)+2)
	blocks = append(blocks, s.textBlock, s.thinkingBlock)
	for _, index := range s.toolBlocks {
		blocks = append(blocks, index)
	}
	sort.Ints(blocks)
	for _, index := range blocks {
		if index < 0 {
			continue
		}
		if err := s.emit("content_block_stop", map[string]any{
			"type":  "content_block_stop",
			"index": index,
		}); err != nil {
			return err
		}
	}
	stopReason := s.stopReason
	if stopReason == "" {
		stopReason = "end_turn"
	}
	if err := s.emit("message_delta", map[string]any{
		"type":  "message_delta",
		"delta": map[string]any{"stop_reason": stopReason, "stop_sequence": nil},
		"usage": map[string]any{"output_tokens": s.completion},
	}); err != nil {
		return err
	}
	return s.emit("message_stop", map[string]any{"type": "message_stop"})
}

func (s *OpenAIToAnthropicStream) addUsage(usage map[string]any) {
	prompt, _ := intValue(usage["prompt_tokens"])
	completion, _ := intValue(usage["completion_tokens"])
	if prompt > s.prompt {
		s.prompt = prompt
	}
	if completion > s.completion {
		s.completion = completion
	}
}

// Error reports an interrupted upstream stream as an Anthropic error event.
func (s *OpenAIToAnthropicStream) Error(message string) error {
	return s.emitError(map[string]any{"error": map[string]any{"message": message}})
}

func (s *OpenAIToAnthropicStream) emitError(payload map[string]any) error {
	message := "upstream stream error"
	if nested, ok := payload["error"].(map[string]any); ok {
		if text := stringField(nested, "message"); text != "" {
			message = text
		}
	}
	return s.emit("error", map[string]any{
		"type":  "error",
		"error": map[string]any{"type": "api_error", "message": message},
	})
}

func parseEventData(data string) (map[string]any, bool) {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" || trimmed == "[DONE]" {
		return nil, false
	}
	var payload map[string]any
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil || payload == nil {
		return nil, false
	}
	return payload, true
}
