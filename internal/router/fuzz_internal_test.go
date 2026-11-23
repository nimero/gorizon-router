package router

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorizon-router/internal/domain"
)

func FuzzUsageReader(f *testing.F) {
	f.Add([]byte(`data: {"usage":{"prompt_tokens":1,"completion_tokens":2}}` + "\n\n"))
	f.Add([]byte("data: {\"message\":{\"usage\":{\"input_tokens\":3,\"output_tokens\":4}}}\n\n"))
	f.Add([]byte(`data: {"choices":[{"delta":{"content":"hi"}}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		reader := newUsageReader(io.NopCloser(bytes.NewReader(data)), "chat")
		buf := make([]byte, 7)
		for {
			if _, err := reader.Read(buf); err != nil {
				break
			}
		}
		prompt, completion := reader.Tokens()
		if prompt < 0 || completion < 0 {
			t.Fatalf("negative tokens: %d/%d", prompt, completion)
		}
	})
}

func FuzzApplyCompatBody(f *testing.F) {
	f.Add(`{"messages":[{"role":"developer","content":"x"},{"role":"developer","content":"y"}]}`, `{"role_mapping":{"developer":"system"},"merge_consecutive_roles":true}`)
	f.Add(`{"messages":[{"role":"tool","tool_call_id":"1","content":"x"}],"store":true}`, `{"strip_fields":["store"]}`)
	f.Fuzz(func(t *testing.T, body, compat string) {
		cfg, err := domain.ParseCompat(compat)
		if err != nil {
			return
		}
		payload, err := decodeJSONObject([]byte(body))
		if err != nil {
			return
		}
		applyCompatBody(payload, cfg)
		if _, err := json.Marshal(payload); err != nil {
			t.Fatalf("marshal compat result: %v", err)
		}
	})
}

func FuzzReadMultipart(f *testing.F) {
	f.Add([]byte("--x\r\nContent-Disposition: form-data; name=\"model\"\r\n\r\nm\r\n--x--\r\n"))
	f.Add([]byte("--x\r\nContent-Disposition: form-data; name=\"file\"; filename=\"a.bin\"\r\n\r\nabc\r\n--x--\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		request := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", bytes.NewReader(data))
		request.Header.Set("Content-Type", "multipart/form-data; boundary=x")
		body, _, cleanup, err := readMultipart(request)
		if err != nil {
			return
		}
		defer cleanup()
		_, _ = io.Copy(io.Discard, body)
	})
}
