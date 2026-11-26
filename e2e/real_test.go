//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRealProvider sends real traffic through gorizon to a real provider.
// It runs only when the variables are set; the key never leaves the process
// and is not printed.
//
//	GORIZON_E2E_REAL_BASE_URL   https://openrouter.ai/api/v1
//	GORIZON_E2E_REAL_KEY        provider API key
//	GORIZON_E2E_REAL_MODEL      model id at the provider
//	GORIZON_E2E_REAL_PROTOCOL   openai (default) or anthropic
//	GORIZON_E2E_REAL_CURRENCY   price currency of the provider, e.g. RUB (optional)
//	GORIZON_E2E_REAL_PROBE      balance probe JSON, e.g. {"path":"/v1/credits","fields":{"balance":"data.balance"}} (optional)
func TestRealProvider(t *testing.T) {
	base := strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_BASE_URL"))
	secret := strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_KEY"))
	model := strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_MODEL"))
	if base == "" || secret == "" || model == "" {
		t.Skip("set GORIZON_E2E_REAL_BASE_URL, GORIZON_E2E_REAL_KEY and GORIZON_E2E_REAL_MODEL")
	}
	protocol := strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_PROTOCOL"))
	if protocol == "" {
		protocol = "openai"
	}

	a := newAdmin(t, adminPassword)
	alias := "real-" + fmt.Sprint(time.Now().UnixNano())
	p := a.provider(t, providerSpec{
		Name: alias, Protocol: protocol, BaseURL: base,
		PriceCurrency: strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_CURRENCY")),
		Keys:          []string{secret},
		Models:        []modelSpec{{ID: model, Alias: alias, In: 1, Out: 1}},
	})
	key := a.clientKey(t, map[string]any{"name": alias})

	path := "/v1/chat/completions"
	body := map[string]any{"model": alias, "max_tokens": 16,
		"messages": []map[string]string{{"role": "user", "content": "Reply with the single word: pong"}}}
	if protocol == "anthropic" {
		path = "/v1/messages"
	}

	t.Run("non-stream", func(t *testing.T) {
		r := api(t, apiCall{Path: path, Key: key.Key, Body: body, Timeout: 90 * time.Second})
		expectStatus(t, r, http.StatusOK)
		entry := a.waitLog(t, r.ID)
		if entry.PromptTokens == 0 || entry.CompletionTokens == 0 {
			t.Errorf("tokens = %d/%d; usage was not read", entry.PromptTokens, entry.CompletionTokens)
		}
		t.Logf("tokens %d/%d cost %.6f", entry.PromptTokens, entry.CompletionTokens, entry.Cost)
	})

	t.Run("stream", func(t *testing.T) {
		streamBody := map[string]any{}
		for k, v := range body {
			streamBody[k] = v
		}
		streamBody["stream"] = true
		if protocol == "openai" {
			streamBody["stream_options"] = map[string]bool{"include_usage": true}
		}
		r := api(t, apiCall{Path: path, Key: key.Key, Body: streamBody, Timeout: 90 * time.Second})
		expectStatus(t, r, http.StatusOK)
		if !bytes.Contains(r.Body, []byte("data:")) {
			t.Fatalf("not an SSE body: %s", truncate(r.Body))
		}
		entry := a.waitLog(t, r.ID)
		if entry.CompletionTokens == 0 {
			t.Errorf("stream completion tokens = 0")
		}
		t.Logf("stream tokens %d/%d", entry.PromptTokens, entry.CompletionTokens)
	})

	if raw := strings.TrimSpace(os.Getenv("GORIZON_E2E_REAL_PROBE")); raw != "" {
		t.Run("balance-probe", func(t *testing.T) {
			var cfg any
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				t.Fatalf("GORIZON_E2E_REAL_PROBE is not JSON: %v", err)
			}
			var out struct {
				Balance  float64 `json:"balance"`
				Currency string  `json:"currency"`
			}
			a.call(t, http.MethodPost, fmt.Sprintf("/admin/providers/%d/balance-probe/test", p.ID),
				map[string]any{"key_id": p.KeyIDs[0], "config": cfg}, http.StatusOK, &out)
			t.Logf("balance %.2f %s", out.Balance, out.Currency)
		})
	}
}
