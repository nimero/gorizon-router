package router

import (
	"encoding/json"
	"io"
	"testing"

	"gorizon-router/internal/domain"
)

func TestProviderCompatRewritesBody(t *testing.T) {
	cfg := domain.CompatConfig{
		StripFields:           []string{"store"},
		RenameFields:          map[string]string{"max_completion_tokens": "max_tokens"},
		RoleMapping:           map[string]string{"developer": "system"},
		MergeConsecutiveRoles: true,
		StripEmptyToolContent: true,
	}
	raw := `{"model":"m","store":true,"max_completion_tokens":10,"messages":[
		{"role":"developer","content":"a"},
		{"role":"system","content":"b"},
		{"role":"assistant","content":"","tool_calls":[{"id":"1"}]}
	]}`

	body, shape, err := applyProviderCompat(nil, requestShape{Raw: []byte(raw)}, cfg)
	if err != nil {
		t.Fatalf("applyProviderCompat: %v", err)
	}
	mutated, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(mutated, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if _, ok := payload["store"]; ok {
		t.Error("store was not stripped")
	}
	if payload["max_tokens"] != float64(10) {
		t.Errorf("max_tokens = %v", payload["max_tokens"])
	}
	messages, ok := payload["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("messages = %v", payload["messages"])
	}
	first, ok := messages[0].(map[string]any)
	if !ok || first["role"] != "system" || first["content"] != "a\n\nb" {
		t.Errorf("merged message = %#v", messages[0])
	}
	assistant, ok := messages[1].(map[string]any)
	if !ok {
		t.Fatalf("assistant = %#v", messages[1])
	}
	if _, ok := assistant["content"]; ok {
		t.Error("empty tool content was not stripped")
	}
	if shape.Size != int64(len(mutated)) {
		t.Errorf("shape size = %d, want %d", shape.Size, len(mutated))
	}
}

func TestProviderCompatMergesMultimodalContent(t *testing.T) {
	cfg := domain.CompatConfig{MergeConsecutiveRoles: true}
	raw := `{"messages":[
		{"role":"user","content":"first"},
		{"role":"user","content":[{"type":"text","text":"second"}]}
	]}`
	body, _, err := applyProviderCompat(nil, requestShape{Raw: []byte(raw)}, cfg)
	if err != nil {
		t.Fatalf("applyProviderCompat: %v", err)
	}
	mutated, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(mutated, &payload); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	messages := payload["messages"].([]any)
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	message := messages[0].(map[string]any)
	parts, ok := message["content"].([]any)
	if !ok || len(parts) != 2 {
		t.Fatalf("content = %#v", message["content"])
	}
}
