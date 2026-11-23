package translate_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gorizon-router/internal/translate"
)

var update = flag.Bool("update", false, "rewrite golden files")

func TestMain(m *testing.M) {
	translate.DefaultMaxTokens = 4096
	os.Exit(m.Run())
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatalf("mkdir testdata: %v", err)
		}
		if err := os.WriteFile(path, prettyJSON(t, got), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s (run with -update): %v", path, err)
	}
	if !jsonEqual(t, got, want) {
		t.Errorf("%s mismatch\n got: %s\nwant: %s", name, prettyJSON(t, got), want)
	}
}

func prettyJSON(t *testing.T, raw []byte) []byte {
	t.Helper()
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("unmarshal for pretty print: %v\n%s", err, raw)
	}
	out, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("marshal pretty: %v", err)
	}
	return append(out, '\n')
}

func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		t.Fatalf("unmarshal left: %v", err)
	}
	if err := json.Unmarshal(b, &right); err != nil {
		t.Fatalf("unmarshal right: %v", err)
	}
	return reflect.DeepEqual(left, right)
}

func TestOpenAIRequestToAnthropic(t *testing.T) {
	cases := map[string]string{
		"request_text": `{"model":"m","messages":[{"role":"user","content":"hello"}],"max_tokens":100,"temperature":0.2,"top_p":0.9,"stop":["END"]}`,
		"request_system": `{"model":"m","messages":[
			{"role":"system","content":"be brief"},
			{"role":"developer","content":[{"type":"text","text":"be exact"}]},
			{"role":"user","content":"hello"}
		]}`,
		"request_image": `{"model":"m","messages":[{"role":"user","content":[
			{"type":"text","text":"what is this"},
			{"type":"image_url","image_url":{"url":"data:image/png;base64,aGVsbG8="}}
		]}]}`,
		"request_tools": `{"model":"m","messages":[{"role":"user","content":"weather?"}],
			"tools":[{"type":"function","function":{"name":"get_weather","description":"city weather",
			"parameters":{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}}}],
			"tool_choice":"required","parallel_tool_calls":false}`,
		"request_tool_result": `{"model":"m","messages":[
			{"role":"user","content":"weather?"},
			{"role":"assistant","content":null,"tool_calls":[
				{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}},
				{"id":"call_2","type":"function","function":{"name":"get_time","arguments":"not json"}}
			]},
			{"role":"tool","tool_call_id":"call_1","content":"sunny"},
			{"role":"tool","tool_call_id":"call_2","content":"noon"}
		]}`,
		"request_thinking": `{"model":"m","messages":[{"role":"user","content":"think"}],"reasoning_effort":"high","max_completion_tokens":20000}`,
	}
	for name, input := range cases {
		got, err := translate.OpenAIRequestToAnthropic([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, name, got)
	}
}

func TestAnthropicRequestToOpenAI(t *testing.T) {
	cases := map[string]string{
		"anthropic_request_text": `{"model":"m","max_tokens":100,"messages":[{"role":"user","content":"hello"}],"temperature":0.2,"stop_sequences":["END"]}`,
		"anthropic_request_system": `{"model":"m","max_tokens":10,
			"system":[{"type":"text","text":"be brief"},{"type":"text","text":"be exact"}],
			"messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`,
		"anthropic_request_image": `{"model":"m","max_tokens":10,"messages":[{"role":"user","content":[
			{"type":"text","text":"what is this"},
			{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8="}}
		]}]}`,
		"anthropic_request_tools": `{"model":"m","max_tokens":10,"messages":[{"role":"user","content":"weather?"}],
			"tools":[{"name":"get_weather","description":"city weather","input_schema":{"type":"object","properties":{"city":{"type":"string"}}}}],
			"tool_choice":{"type":"any","disable_parallel_tool_use":true}}`,
		"anthropic_request_tool_result": `{"model":"m","max_tokens":10,"messages":[
			{"role":"user","content":"weather?"},
			{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{"city":"Paris"}}]},
			{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"sunny"}]}
		]}`,
		"anthropic_request_thinking": `{"model":"m","max_tokens":20000,"messages":[{"role":"user","content":"think"}],
			"thinking":{"type":"enabled","budget_tokens":4096}}`,
	}
	for name, input := range cases {
		got, err := translate.AnthropicRequestToOpenAI([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, name, got)
	}
}

func TestResponseTranslation(t *testing.T) {
	anthropicResponse := `{"id":"msg_1","type":"message","role":"assistant","model":"m",
		"content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn",
		"usage":{"input_tokens":10,"output_tokens":4,"cache_read_input_tokens":6}}`
	got, err := translate.AnthropicResponseToOpenAI([]byte(anthropicResponse), "public")
	if err != nil {
		t.Fatalf("anthropic response: %v", err)
	}
	golden(t, "anthropic_response_text", got)

	anthropicTools := `{"id":"msg_2","type":"message","role":"assistant","model":"m",
		"content":[{"type":"text","text":"checking"},{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{"city":"Paris"}}],
		"stop_reason":"tool_use","usage":{"input_tokens":5,"output_tokens":3}}`
	got, err = translate.AnthropicResponseToOpenAI([]byte(anthropicTools), "public")
	if err != nil {
		t.Fatalf("anthropic tools response: %v", err)
	}
	golden(t, "anthropic_response_tool_use", got)

	openAIResponse := `{"id":"chatcmpl-1","object":"chat.completion","model":"m",
		"choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":10,"completion_tokens":4,"total_tokens":14,"prompt_tokens_details":{"cached_tokens":3}}}`
	got, err = translate.OpenAIResponseToAnthropic([]byte(openAIResponse), "public")
	if err != nil {
		t.Fatalf("openai response: %v", err)
	}
	golden(t, "openai_response_text", got)

	openAITools := `{"id":"chatcmpl-2","object":"chat.completion","model":"m",
		"choices":[{"index":0,"message":{"role":"assistant","content":null,"tool_calls":[
			{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}},
			{"id":"call_2","type":"function","function":{"name":"get_time","arguments":"{}"}}
		]},"finish_reason":"length"}],
		"usage":{"prompt_tokens":5,"completion_tokens":3}}`
	got, err = translate.OpenAIResponseToAnthropic([]byte(openAITools), "public")
	if err != nil {
		t.Fatalf("openai tools response: %v", err)
	}
	golden(t, "openai_response_tool_calls", got)

	got = translate.ErrorToAnthropic([]byte(`{"error":{"message":"slow down","type":"rate_limit_error"}}`), 429)
	golden(t, "error_to_anthropic_429", got)
	got = translate.ErrorToOpenAI([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"bad field"}}`), 400)
	golden(t, "error_to_openai_400", got)
}

func TestResponsesRequestToOpenAI(t *testing.T) {
	cases := map[string]string{
		"responses_request_string": `{"model":"m","instructions":"be brief","input":"hello","max_output_tokens":100,"temperature":0.2}`,
		"responses_request_items": `{"model":"m","input":[
			{"type":"message","role":"user","content":[{"type":"input_text","text":"weather?"}]},
			{"type":"function_call","call_id":"call_1","name":"get_weather","arguments":"{\"city\":\"Paris\"}"},
			{"type":"function_call_output","call_id":"call_1","output":"sunny"}
		],"tools":[{"type":"function","name":"get_weather","description":"city weather","parameters":{"type":"object"}}],
		"tool_choice":{"type":"function","name":"get_weather"},"reasoning":{"effort":"medium"}}`,
	}
	for name, input := range cases {
		got, err := translate.ResponsesRequestToOpenAI([]byte(input))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		golden(t, name, got)
	}
}

func TestResponsesRequestRejectsStatefulAndBuiltinFeatures(t *testing.T) {
	cases := map[string]string{
		"previous": `{"model":"m","input":"x","previous_response_id":"resp_1"}`,
		"store":    `{"model":"m","input":"x","store":true}`,
		"web":      `{"model":"m","input":"x","tools":[{"type":"web_search"}]}`,
	}
	for name, input := range cases {
		if _, err := translate.ResponsesRequestToOpenAI([]byte(input)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestOpenAIResponseToResponses(t *testing.T) {
	input := `{"id":"chatcmpl-1","object":"chat.completion","model":"m",
		"choices":[{"index":0,"message":{"role":"assistant","content":"hello","tool_calls":[
			{"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{\"city\":\"Paris\"}"}}
		]},"finish_reason":"tool_calls"}],
		"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`
	got, err := translate.OpenAIResponseToResponses([]byte(input), "public")
	if err != nil {
		t.Fatalf("response: %v", err)
	}
	golden(t, "openai_response_to_responses", got)
}

func TestResponsesStreamEvents(t *testing.T) {
	want, _ := streamOutput(t, openAIStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
		return translate.NewOpenAIToResponsesStream(buffer, "public")
	}, len(openAIStream))
	for _, chunk := range []int{1, 3, 7, 32} {
		got, _ := streamOutput(t, openAIStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
			return translate.NewOpenAIToResponsesStream(buffer, "public")
		}, chunk)
		if got != want {
			t.Errorf("chunk %d differs\n got: %s\nwant: %s", chunk, got, want)
		}
	}
	for _, expected := range []string{
		"event: response.created",
		"event: response.output_item.added",
		"event: response.output_text.delta",
		`"delta":"Hel"`,
		`"type":"function_call"`,
		"event: response.function_call_arguments.delta",
		"event: response.output_item.done",
		"event: response.completed",
		`"input_tokens":10`,
	} {
		if !strings.Contains(want, expected) {
			t.Errorf("responses stream missing %q:\n%s", expected, want)
		}
	}
}

func TestOpenAIRequestRejectsUnsupportedFields(t *testing.T) {
	cases := map[string]string{
		"logprobs":        `{"model":"m","messages":[{"role":"user","content":"x"}],"logprobs":true}`,
		"n":               `{"model":"m","messages":[{"role":"user","content":"x"}],"n":2}`,
		"response_format": `{"model":"m","messages":[{"role":"user","content":"x"}],"response_format":{"type":"json_schema","json_schema":{"name":"x"}}}`,
	}
	for name, input := range cases {
		if _, err := translate.OpenAIRequestToAnthropic([]byte(input)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestErrorToClientPreservesStatusShape(t *testing.T) {
	openAI := translate.ErrorToOpenAI([]byte(`{"type":"error","error":{"type":"rate_limit_error","message":"slow"}}`), 429)
	var payload struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(openAI, &payload); err != nil {
		t.Fatalf("openai error json: %v", err)
	}
	if payload.Error.Message != "slow" || payload.Error.Type != "rate_limit_error" {
		t.Errorf("openai error = %+v", payload)
	}

	anthropic := translate.ErrorToAnthropic([]byte(`{"error":{"message":"invalid","type":"invalid_request_error"}}`), 400)
	var anthro struct {
		Type  string `json:"type"`
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	if err := json.Unmarshal(anthropic, &anthro); err != nil {
		t.Fatalf("anthropic error json: %v", err)
	}
	if anthro.Type != "error" || anthro.Error.Type != "invalid_request_error" || anthro.Error.Message != "invalid" {
		t.Errorf("anthropic error = %+v", anthro)
	}
}

func streamOutput(t *testing.T, input string, newStream func(*bytes.Buffer) translate.StreamTranslator, chunk int) (string, translate.StreamTranslator) {
	t.Helper()
	buffer := &bytes.Buffer{}
	stream := newStream(buffer)
	for start := 0; start < len(input); start += chunk {
		end := start + chunk
		if end > len(input) {
			end = len(input)
		}
		if _, err := stream.Write([]byte(input[start:end])); err != nil {
			t.Fatalf("write chunk %d: %v", start, err)
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return buffer.String(), stream
}

const anthropicStream = `event: message_start
data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":10,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hel"}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"lo"}}

event: content_block_start
data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"get_weather","input":{}}}

event: content_block_delta
data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"city\":"}}

event: content_block_delta
data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"Paris\"}"}}

event: content_block_stop
data: {"type":"content_block_stop","index":1}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":5}}

event: message_stop
data: {"type":"message_stop"}

`

const openAIStream = `data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":""},"finish_reason":null}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"content":"Hel"},"finish_reason":null}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":null}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_weather","arguments":""}}]},"finish_reason":null}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"city\":\"Paris\"}"}}]},"finish_reason":null}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}

data: {"id":"chatcmpl-1","object":"chat.completion.chunk","model":"m","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}

data: [DONE]

`

func TestAnthropicToOpenAIStreamIsChunkIndependent(t *testing.T) {
	want, _ := streamOutput(t, anthropicStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
		stream := translate.NewAnthropicToOpenAIStream(buffer, "public")
		if setter, ok := stream.(interface{ SetIncludeUsage(bool) }); ok {
			setter.SetIncludeUsage(true)
		}
		return stream
	}, len(anthropicStream))
	for _, chunk := range []int{1, 2, 3, 5, 7, 13, 64} {
		got, _ := streamOutput(t, anthropicStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
			stream := translate.NewAnthropicToOpenAIStream(buffer, "public")
			if setter, ok := stream.(interface{ SetIncludeUsage(bool) }); ok {
				setter.SetIncludeUsage(true)
			}
			return stream
		}, chunk)
		if got != want {
			t.Errorf("chunk %d differs\n got: %s\nwant: %s", chunk, got, want)
		}
	}
	for _, expected := range []string{`"role":"assistant"`, `"content":"Hel"`, `"arguments":"{\"city\":"`, `"finish_reason":"tool_calls"`, `"prompt_tokens":10`, "data: [DONE]"} {
		if !strings.Contains(want, expected) {
			t.Errorf("translated stream missing %q:\n%s", expected, want)
		}
	}
}

func TestOpenAIToAnthropicStreamIsChunkIndependent(t *testing.T) {
	want, _ := streamOutput(t, openAIStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
		return translate.NewOpenAIToAnthropicStream(buffer, "public")
	}, len(openAIStream))
	for _, chunk := range []int{1, 2, 3, 5, 7, 13, 64} {
		got, _ := streamOutput(t, openAIStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
			return translate.NewOpenAIToAnthropicStream(buffer, "public")
		}, chunk)
		if got != want {
			t.Errorf("chunk %d differs\n got: %s\nwant: %s", chunk, got, want)
		}
	}
	for _, expected := range []string{"event: message_start", "event: content_block_start", `"type":"text_delta"`, `"type":"tool_use"`, `"partial_json":"{\"city\":\"Paris\"}"`, `"stop_reason":"tool_use"`, "event: message_stop"} {
		if !strings.Contains(want, expected) {
			t.Errorf("translated stream missing %q:\n%s", expected, want)
		}
	}
}

func TestStreamUsage(t *testing.T) {
	_, stream := streamOutput(t, anthropicStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
		return translate.NewAnthropicToOpenAIStream(buffer, "public")
	}, 4)
	prompt, completion := stream.Usage()
	if prompt != 10 || completion != 5 {
		t.Errorf("anthropic usage = %d/%d, want 10/5", prompt, completion)
	}
	_, stream = streamOutput(t, openAIStream, func(buffer *bytes.Buffer) translate.StreamTranslator {
		return translate.NewOpenAIToAnthropicStream(buffer, "public")
	}, 4)
	prompt, completion = stream.Usage()
	if prompt != 10 || completion != 5 {
		t.Errorf("openai usage = %d/%d, want 10/5", prompt, completion)
	}
}
