package translate_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"gorizon-router/internal/translate"
)

func FuzzOpenAIRequestToAnthropic(f *testing.F) {
	f.Add([]byte(`{"model":"m","messages":[{"role":"user","content":"hi"}],"max_tokens":10}`))
	f.Add([]byte(`{"model":"m","messages":[{"role":"assistant","tool_calls":[{"id":"1","function":{"name":"f","arguments":"{}"}}]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := translate.OpenAIRequestToAnthropic(data)
		if err != nil {
			return
		}
		checkJSON(t, out)
	})
}

func FuzzAnthropicRequestToOpenAI(f *testing.F) {
	f.Add([]byte(`{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"hi"}]}`))
	f.Add([]byte(`{"model":"m","max_tokens":10,"system":"s","messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"1","content":"ok"}]}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := translate.AnthropicRequestToOpenAI(data)
		if err != nil {
			return
		}
		checkJSON(t, out)
	})
}

func FuzzAnthropicResponseToOpenAI(f *testing.F) {
	f.Add([]byte(`{"id":"m","type":"message","content":[{"type":"text","text":"hi"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":2}}`))
	f.Add([]byte(`{"id":"m","type":"message","content":[{"type":"tool_use","id":"1","name":"f","input":{}}],"stop_reason":"tool_use"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := translate.AnthropicResponseToOpenAI(data, "m")
		if err != nil {
			return
		}
		checkJSON(t, out)
	})
}

func FuzzOpenAIResponseToAnthropic(f *testing.F) {
	f.Add([]byte(`{"id":"c","choices":[{"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":2}}`))
	f.Add([]byte(`{"id":"c","choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"1","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := translate.OpenAIResponseToAnthropic(data, "m")
		if err != nil {
			return
		}
		checkJSON(t, out)
	})
}

func FuzzResponsesRequestToOpenAI(f *testing.F) {
	f.Add([]byte(`{"model":"m","input":"hi"}`))
	f.Add([]byte(`{"model":"m","instructions":"s","input":[{"type":"function_call_output","call_id":"1","output":"ok"}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := translate.ResponsesRequestToOpenAI(data)
		if err != nil {
			return
		}
		checkJSON(t, out)
	})
}

func FuzzAnthropicToOpenAIStream(f *testing.F) {
	f.Add([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m\",\"usage\":{\"input_tokens\":1}}}\n\n"))
	f.Add([]byte("event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hi\"}}\n\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkStream(t, data, func(w *bytes.Buffer) translate.StreamTranslator {
			return translate.NewAnthropicToOpenAIStream(w, "m")
		})
	})
}

func FuzzOpenAIToAnthropicStream(f *testing.F) {
	f.Add([]byte(`data: {"id":"c","choices":[{"delta":{"content":"hi"},"finish_reason":null}]}` + "\n\n"))
	f.Add([]byte(`data: {"id":"c","choices":[{"delta":{"tool_calls":[{"index":0,"id":"1","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n" + "data: [DONE]\n\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkStream(t, data, func(w *bytes.Buffer) translate.StreamTranslator {
			return translate.NewOpenAIToAnthropicStream(w, "m")
		})
	})
}

func FuzzOpenAIToResponsesStream(f *testing.F) {
	f.Add([]byte(`data: {"id":"c","choices":[{"delta":{"content":"hi"},"finish_reason":null}]}` + "\n\n"))
	f.Add([]byte(`data: {"id":"c","choices":[{"delta":{"tool_calls":[{"index":0,"id":"1","function":{"name":"f","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n" + "data: [DONE]\n\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkStream(t, data, func(w *bytes.Buffer) translate.StreamTranslator {
			return translate.NewOpenAIToResponsesStream(w, "m")
		})
	})
}

func checkJSON(t *testing.T, raw []byte) {
	t.Helper()
	if !json.Valid(raw) {
		t.Fatalf("translator produced invalid json: %s", raw)
	}
}

func checkStream(t *testing.T, data []byte, newStream func(*bytes.Buffer) translate.StreamTranslator) {
	t.Helper()
	var out bytes.Buffer
	stream := newStream(&out)
	if _, err := stream.Write(data); err != nil {
		return
	}
	if err := stream.Close(); err != nil {
		return
	}
	prompt, completion := stream.Usage()
	if prompt < 0 || completion < 0 {
		t.Fatalf("negative usage: %d/%d", prompt, completion)
	}
	for _, line := range strings.Split(out.String(), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		if !json.Valid([]byte(payload)) {
			t.Fatalf("stream emitted invalid json: %s", payload)
		}
	}
}
