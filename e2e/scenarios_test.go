//go:build e2e

package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAdminSecurityHeaders(t *testing.T) {
	a := newAdmin(t, adminPassword)
	for _, path := range []string{"/admin/", "/admin/status", "/admin/providers", "/admin/does-not-exist"} {
		status, _, header := a.raw(http.MethodGet, path, nil, nil)
		if status == 0 {
			t.Fatalf("GET %s failed", path)
		}
		for name, want := range map[string]string{
			"X-Content-Type-Options": "nosniff",
			"Referrer-Policy":        "no-referrer",
			"X-Frame-Options":        "DENY",
		} {
			if got := header.Get(name); got != want {
				t.Errorf("GET %s: %s = %q, want %q", path, name, got, want)
			}
		}
		if csp := header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("GET %s: CSP = %q", path, csp)
		}
	}

	anon := &admin{client: &http.Client{Timeout: 10 * time.Second}, base: gz.base}
	status, _, header := anon.raw(http.MethodGet, "/admin/status", nil, nil)
	if status != http.StatusUnauthorized {
		t.Errorf("anonymous /admin/status = %d, want 401", status)
	}
	if header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("401 admin response lacks security headers")
	}
}

func TestAdminSessionCookieAndOrigin(t *testing.T) {
	jar := &http.Client{Timeout: 10 * time.Second}
	req, _ := http.NewRequest(http.MethodPost, gz.base+"/admin/login", strings.NewReader(`{"password":"`+adminPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := jar.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	var session *http.Cookie
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gorizon_admin" {
			session = cookie
		}
	}
	if session == nil {
		t.Fatal("login did not set gorizon_admin")
	}
	if !session.HttpOnly || session.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie flags HttpOnly=%v SameSite=%v", session.HttpOnly, session.SameSite)
	}

	a := newAdmin(t, adminPassword)
	status, body, _ := a.raw(http.MethodPost, "/admin/settings",
		map[string]string{"key": "e2e_origin", "value": "x"},
		http.Header{"Origin": {"https://evil.example"}})
	if status != http.StatusForbidden {
		t.Errorf("cross-origin admin mutation = %d, want 403: %s", status, truncate(body))
	}
	status, _, _ = a.raw(http.MethodPost, "/admin/settings",
		map[string]string{"key": "e2e_origin", "value": "x"},
		http.Header{"Origin": {gz.base}})
	if status != http.StatusCreated {
		t.Errorf("same-origin admin mutation = %d, want 201", status)
	}

	bad, status, err := tryAdmin("definitely-wrong")
	if err != nil || bad == nil {
		t.Fatal(err)
	}
	if status != http.StatusUnauthorized {
		t.Errorf("wrong password login = %d, want 401", status)
	}
}

func TestChatNonStreamAndAccounting(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-basic", Keys: []string{"sk-basic"},
		Models: []modelSpec{{ID: "e2e-ok", In: 1000, Out: 2000, Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "basic"})

	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok", false)})
	expectStatus(t, r, http.StatusOK)
	if !bytes.Contains(r.Body, []byte(`"hello"`)) {
		t.Fatalf("body = %s", truncate(r.Body))
	}
	if r.Header.Get("X-Gorizon-Cost") == "" {
		t.Error("X-Gorizon-Cost header missing")
	}
	entry := a.waitLog(t, r.ID)
	if entry.PromptTokens != 3 || entry.CompletionTokens != 1 {
		t.Errorf("tokens = %d/%d, want 3/1", entry.PromptTokens, entry.CompletionTokens)
	}
	want := (3*1000.0 + 1*2000.0) / 1e6
	if math.Abs(entry.Cost-want) > want*0.01 {
		t.Errorf("cost = %v, want %v", entry.Cost, want)
	}
}

func TestStreamUsageInEveryChunkIsNotSummed(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-chunks", Keys: []string{"sk-chunks"},
		Models: []modelSpec{{ID: "e2e-usage-chunks", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "chunks"})

	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-usage-chunks", true)})
	expectStatus(t, r, http.StatusOK)
	if !bytes.Contains(r.Body, []byte("[DONE]")) {
		t.Fatalf("stream did not finish: %s", truncate(r.Body))
	}
	entry := a.waitLog(t, r.ID)
	if entry.PromptTokens != 5 || entry.CompletionTokens != 3 {
		t.Errorf("tokens = %d/%d, want 5/3 (cumulative usage must not be summed)", entry.PromptTokens, entry.CompletionTokens)
	}
}

func TestAnthropicPassthroughUsage(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-anth", Protocol: "anthropic", Keys: []string{"sk-anth"},
		Models: []modelSpec{{ID: "e2e-anth", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "anth"})

	body := map[string]any{"model": "e2e-anth", "max_tokens": 16, "stream": true,
		"messages": []map[string]string{{"role": "user", "content": "hello"}}}
	r := api(t, apiCall{Path: "/v1/messages", Key: key.Key, Body: body,
		Header: http.Header{"Anthropic-Version": {"2023-06-01"}}})
	expectStatus(t, r, http.StatusOK)
	if !bytes.Contains(r.Body, []byte("message_stop")) {
		t.Fatalf("stream = %s", truncate(r.Body))
	}
	entry := a.waitLog(t, r.ID)
	if entry.PromptTokens != 7 || entry.CompletionTokens != 4 {
		t.Errorf("stream tokens = %d/%d, want 7/4", entry.PromptTokens, entry.CompletionTokens)
	}
	if got := up.Header("e2e-anth").Get("x-api-key"); got != "sk-anth" {
		t.Errorf("anthropic upstream x-api-key = %q", got)
	}

	body["stream"] = false
	r = api(t, apiCall{Path: "/v1/messages", Key: key.Key, Body: body})
	expectStatus(t, r, http.StatusOK)
	entry = a.waitLog(t, r.ID)
	if entry.PromptTokens != 7 || entry.CompletionTokens != 4 {
		t.Errorf("non-stream tokens = %d/%d, want 7/4", entry.PromptTokens, entry.CompletionTokens)
	}
}

func TestTranslateAnthropicClientToOpenAIUpstream(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-xlate", Keys: []string{"sk-xlate"},
		Models: []modelSpec{{ID: "e2e-ok-xlate", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "xlate"})

	body := map[string]any{"model": "e2e-ok-xlate", "max_tokens": 16,
		"messages": []map[string]string{{"role": "user", "content": "hello"}}}
	r := api(t, apiCall{Path: "/v1/messages", Key: key.Key, Body: body})
	expectStatus(t, r, http.StatusOK)
	var msg struct {
		Type    string `json:"type"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(r.Body, &msg); err != nil || msg.Type != "message" || len(msg.Content) == 0 || msg.Content[0].Text != "hello" {
		t.Fatalf("translated response = %s", truncate(r.Body))
	}

	body["stream"] = true
	r = api(t, apiCall{Path: "/v1/messages", Key: key.Key, Body: body})
	expectStatus(t, r, http.StatusOK)
	for _, event := range []string{"message_start", "content_block_delta", "message_stop"} {
		if !bytes.Contains(r.Body, []byte(event)) {
			t.Errorf("translated stream lacks %s: %s", event, truncate(r.Body))
		}
	}
}

func TestResponsesAPI(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-resp", Keys: []string{"sk-resp"}, Responses: true,
		Models: []modelSpec{{ID: "e2e-ok-resp", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "resp"})
	r := api(t, apiCall{Path: "/v1/responses", Key: key.Key, Body: map[string]any{"model": "e2e-ok-resp", "input": "hello"}})
	expectStatus(t, r, http.StatusOK)
	if !bytes.Contains(r.Body, []byte("hello")) {
		t.Fatalf("responses body = %s", truncate(r.Body))
	}
}

func TestKeyRotationSkipsRateLimitedKey(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-rot", Keys: []string{"sk-rot-a", "sk-rot-b"},
		Models: []modelSpec{{ID: "e2e-rot", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "rot"})

	for i := 0; i < 3; i++ {
		r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-rot", false)})
		expectStatus(t, r, http.StatusOK)
	}
	if hits := up.Hits("e2e-rot", "sk-rot-a"); hits != 1 {
		t.Errorf("rate-limited key hit %d times, want 1 (cooldown must hold)", hits)
	}
	if hits := up.Hits("e2e-rot", "sk-rot-b"); hits != 3 {
		t.Errorf("healthy key hit %d times, want 3", hits)
	}
}

func TestAllKeysRateLimitedEndsWith429(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-all429", Keys: []string{"sk-x-a", "sk-x-b"},
		Models: []modelSpec{{ID: "e2e-all429", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "all429"})

	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-all429", false), Timeout: 20 * time.Second})
	expectStatus(t, r, http.StatusTooManyRequests)
	if r.Header.Get("Retry-After") == "" {
		t.Error("429 without Retry-After")
	}
	for _, secret := range []string{"sk-x-a", "sk-x-b"} {
		if hits := up.Hits("e2e-all429", secret); hits != 1 {
			t.Errorf("%s hit %d times in one request, want 1", secret, hits)
		}
	}
}

func TestMultipartRetrySendsTheSameFile(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-stt", Keys: []string{"sk-mp-a", "sk-mp-b"},
		Models: []modelSpec{{ID: "e2e-stt", Modality: "stt", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "stt"})

	audio := bytes.Repeat([]byte("RIFF-fake-audio-"), 64<<10)
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	_ = form.WriteField("model", "e2e-stt")
	part, _ := form.CreateFormFile("file", "a.wav")
	_, _ = part.Write(audio)
	_ = form.Close()

	r := api(t, apiCall{Path: "/v1/audio/transcriptions", Key: key.Key, Raw: buf.Bytes(), Type: form.FormDataContentType()})
	expectStatus(t, r, http.StatusOK)
	sum := sha256.Sum256(audio)
	want := hex.EncodeToString(sum[:])
	if got := up.File("e2e-stt", "sk-mp-a"); got != want {
		t.Errorf("first attempt file digest = %q", got)
	}
	if got := up.File("e2e-stt", "sk-mp-b"); got != want {
		t.Errorf("retry file digest = %q, want the original upload", got)
	}
}

func TestLargeJSONResponseIsNotCut(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-big", Keys: []string{"sk-big"},
		Models: []modelSpec{{ID: "e2e-big", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "big"})

	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-big", false)})
	expectStatus(t, r, http.StatusOK)
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatalf("12 MB body is not valid JSON (%d bytes): %v", len(r.Body), err)
	}
	if len(out.Choices) == 0 || len(out.Choices[0].Message.Content) != bigContent {
		t.Fatalf("content length mismatch")
	}
}

func TestClientHeadersDoNotReachUpstream(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-headers", Keys: []string{"sk-headers"},
		Models: []modelSpec{{ID: "e2e-headers", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "headers"})

	leak := http.Header{
		"X-Forwarded-For":  {"198.51.100.7"},
		"X-Forwarded-Host": {"leak.example"},
		"Forwarded":        {"for=198.51.100.7"},
		"X-Real-Ip":        {"198.51.100.7"},
		"Cf-Connecting-Ip": {"198.51.100.7"},
		"True-Client-Ip":   {"198.51.100.7"},
		"Via":              {"1.1 leak"},
		"Origin":           {"https://app.example"},
		"Referer":          {"https://app.example/page"},
		"Sec-Fetch-Mode":   {"cors"},
		"Sec-Ch-Ua":        {`"Chromium";v="130"`},
		"Connection":       {"X-Hop-Secret"},
		"X-Hop-Secret":     {"must-not-pass"},
	}
	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-headers", false), Header: leak})
	expectStatus(t, r, http.StatusOK)

	got := up.Header("e2e-headers")
	for name := range leak {
		if values := got.Values(name); len(values) > 0 {
			t.Errorf("upstream received %s: %q", name, values)
		}
	}
	if auth := got.Get("Authorization"); auth != "Bearer sk-headers" {
		t.Errorf("upstream Authorization = %q, want the provider key, never the client key", auth)
	}

	if values := r.Header.Values("Access-Control-Allow-Origin"); len(values) != 1 || values[0] == "https://evil.example" {
		t.Errorf("client Access-Control-Allow-Origin = %q, want exactly one gorizon value", values)
	}
	for _, name := range []string{"Access-Control-Allow-Credentials", "Alt-Svc", "Strict-Transport-Security"} {
		if values := r.Header.Values(name); len(values) > 0 {
			t.Errorf("client received upstream %s: %q", name, values)
		}
	}
}

func TestIPAllowlistUsesRightmostUntrustedHop(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-acl", Keys: []string{"sk-acl"},
		Models: []modelSpec{{ID: "e2e-ok-acl", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "acl", "allowed_ips": []string{"203.0.113.9"}})

	cases := []struct {
		xff  string
		want int
	}{
		{"6.6.6.6, 203.0.113.9", http.StatusOK},
		{"203.0.113.9, 6.6.6.6", http.StatusForbidden},
		{"", http.StatusForbidden},
	}
	for _, c := range cases {
		header := http.Header{}
		if c.xff != "" {
			header.Set("X-Forwarded-For", c.xff)
		}
		r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-acl", false), Header: header})
		if r.Status != c.want {
			t.Errorf("XFF %q = %d, want %d", c.xff, r.Status, c.want)
		}
	}
}

type clientKeyRow struct {
	ID         int64
	RPDLimit   int64
	RPMLimit   int64
	AllowedIPs []string
	Active     bool
	Name       string
}

func findClientKey(t *testing.T, a *admin, id int64) clientKeyRow {
	t.Helper()
	var page struct {
		Data []clientKeyRow `json:"data"`
	}
	a.call(t, http.MethodGet, "/admin/client-keys", nil, http.StatusOK, &page)
	for _, row := range page.Data {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("client key %d not listed", id)
	return clientKeyRow{}
}

func TestClientKeyToggleAndPartialUpdateKeepLimits(t *testing.T) {
	a := newAdmin(t, adminPassword)
	key := a.clientKey(t, map[string]any{"name": "limits", "rpd_limit": 1000, "rpm_limit": 50,
		"allowed_ips": []string{"10.0.0.0/8"}})
	path := fmt.Sprintf("/admin/client-keys/%d", key.ID)

	check := func(stage string, active bool) {
		row := findClientKey(t, a, key.ID)
		if row.RPDLimit != 1000 || row.RPMLimit != 50 || len(row.AllowedIPs) != 1 || row.AllowedIPs[0] != "10.0.0.0/8" {
			t.Errorf("%s: limits changed: %+v", stage, row)
		}
		if row.Active != active {
			t.Errorf("%s: active = %v, want %v", stage, row.Active, active)
		}
	}
	a.call(t, http.MethodPatch, path, map[string]any{"active": false}, http.StatusOK, nil)
	check("after revoke", false)
	a.call(t, http.MethodPatch, path, map[string]any{"active": true}, http.StatusOK, nil)
	check("after activate", true)
	a.call(t, http.MethodPut, path, map[string]any{"name": "limits-renamed"}, http.StatusOK, nil)
	check("after partial PUT", true)
}

func TestRevokedKeyAndRPMLimit(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-rpm", Keys: []string{"sk-rpm"},
		Models: []modelSpec{{ID: "e2e-ok-rpm", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "rpm", "rpm_limit": 2})

	for i := 0; i < 2; i++ {
		expectStatus(t, api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-rpm", false)}), http.StatusOK)
	}
	expectStatus(t, api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-rpm", false)}), http.StatusTooManyRequests)

	a.call(t, http.MethodPatch, fmt.Sprintf("/admin/client-keys/%d", key.ID), map[string]any{"active": false}, http.StatusOK, nil)
	expectStatus(t, api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-rpm", false)}), http.StatusUnauthorized)
}

func TestDisabledProviderStopsRouting(t *testing.T) {
	a := newAdmin(t, adminPassword)
	p := a.provider(t, providerSpec{Name: "e2e-toggle", Keys: []string{"sk-toggle"},
		Models: []modelSpec{{ID: "e2e-ok-toggle", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "toggle"})
	path := fmt.Sprintf("/admin/providers/%d", p.ID)

	a.call(t, http.MethodPatch, path, map[string]any{"enabled": false}, http.StatusOK, nil)
	before := up.Hits("e2e-ok-toggle", "sk-toggle")
	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-toggle", false)})
	if r.Status < 400 {
		t.Errorf("disabled provider answered %d", r.Status)
	}
	if up.Hits("e2e-ok-toggle", "sk-toggle") != before {
		t.Error("disabled provider still reached the upstream")
	}
	a.call(t, http.MethodPatch, path, map[string]any{"enabled": true}, http.StatusOK, nil)
	expectStatus(t, api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-toggle", false)}), http.StatusOK)
}

func TestMetadataAddressIsRefusedFast(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-metadata", BaseURL: "http://169.254.169.254/v1", Keys: []string{"sk-meta"},
		Models: []modelSpec{{ID: "e2e-ok-meta", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "meta"})

	started := time.Now()
	r := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-meta", false), Timeout: 30 * time.Second})
	if r.Status < 400 {
		t.Fatalf("metadata upstream answered %d", r.Status)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Errorf("metadata dial took %s; the dialer should refuse before connecting", elapsed)
	}
}

func TestSettingsRedaction(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.call(t, http.MethodPost, "/admin/settings", map[string]string{"key": "e2e_api_key", "value": "s3cr3t"}, http.StatusCreated, nil)
	var page struct {
		Data []struct {
			Key   string
			Value string
		} `json:"data"`
	}
	a.call(t, http.MethodGet, "/admin/settings", nil, http.StatusOK, &page)
	for _, row := range page.Data {
		if row.Key == "e2e_api_key" && row.Value != "[redacted]" {
			t.Errorf("secret setting listed as %q", row.Value)
		}
		if strings.HasPrefix(row.Key, "admin_") {
			t.Errorf("reserved setting %s is listed", row.Key)
		}
	}
	status, body, _ := a.raw(http.MethodPut, "/admin/settings/e2e_api_key", map[string]string{"value": "[redacted]"}, nil)
	if status != http.StatusBadRequest || !bytes.Contains(body, []byte("redacted_value")) {
		t.Errorf("PUT [redacted] = %d %s", status, truncate(body))
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete} {
		status, _, _ = a.raw(method, "/admin/settings/admin_jwt_secret", map[string]string{"value": "x"}, nil)
		if status != http.StatusForbidden {
			t.Errorf("%s admin_jwt_secret = %d, want 403", method, status)
		}
	}
}

func TestBalanceProbe(t *testing.T) {
	a := newAdmin(t, adminPassword)
	p := a.provider(t, providerSpec{Name: "e2e-balance", Keys: []string{"sk-balance"}, PriceCurrency: "USD",
		Models: []modelSpec{{ID: "e2e-ok-balance", Currency: "USD"}}})
	path := fmt.Sprintf("/admin/providers/%d/balance-probe/test", p.ID)
	probe := func(target string) map[string]any {
		return map[string]any{"key_id": p.KeyIDs[0], "config": map[string]any{
			"path": target, "fields": map[string]string{"total": "data.total_credits", "used": "data.total_usage"},
			"currency": "USD",
		}}
	}

	var ok struct {
		Balance  float64 `json:"balance"`
		Currency string  `json:"currency"`
	}
	a.call(t, http.MethodPost, path, probe("/v1/credits"), http.StatusOK, &ok)
	if ok.Balance != 100 || ok.Currency != "USD" {
		t.Errorf("balance = %v %s, want 100 USD", ok.Balance, ok.Currency)
	}

	status, body, _ := a.raw(http.MethodPost, path, probe(up.ForeignURL()+"/v1/credits"), nil)
	if status != http.StatusBadRequest {
		t.Errorf("foreign-origin probe = %d %s, want 400", status, truncate(body))
	}
	status, body, _ = a.raw(http.MethodPost, path, probe("//"+strings.TrimPrefix(up.ForeignURL(), "http://")+"/v1/credits"), nil)
	if status == http.StatusOK {
		t.Errorf("protocol-relative probe path reached another host: %s", truncate(body))
	}

	before := up.Hits("foreign", "/v1/credits")
	status, body, _ = a.raw(http.MethodPost, path, probe("/v1/balance-redirect"), nil)
	if status == http.StatusOK {
		t.Errorf("probe followed a cross-origin redirect: %s", truncate(body))
	}
	if up.Hits("foreign", "/v1/credits") != before {
		t.Error("probe request reached the redirect target")
	}

	status, _, _ = a.raw(http.MethodPost, path, probe("/v1/balance-401"), nil)
	if status == http.StatusOK {
		t.Error("401 probe reported success")
	}
	var providers struct {
		Data []struct {
			ID   int64
			Keys []struct {
				ID     int64
				Status string
			}
		} `json:"data"`
	}
	a.call(t, http.MethodGet, "/admin/providers", nil, http.StatusOK, &providers)
	for _, row := range providers.Data {
		if row.ID != p.ID {
			continue
		}
		for _, k := range row.Keys {
			if k.Status != "active" {
				t.Errorf("probe failure changed key status to %q", k.Status)
			}
		}
	}
}

func TestCurrencySyncFromCBRAndProviderCurrency(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-rub", PriceCurrency: "RUB", Keys: []string{"sk-rub"},
		Models: []modelSpec{{ID: "e2e-ok-rub", In: 9000, Out: 9000}}})
	a.provider(t, providerSpec{Name: "e2e-usd", Keys: []string{"sk-usd"},
		Models: []modelSpec{{ID: "e2e-ok-usd", In: 9000, Out: 9000, Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "rub"})

	cfg, _ := json.Marshal(map[string]string{"url": up.URL() + "/cbr.xml", "format": "cbr"})
	status, body, _ := a.raw(http.MethodPut, "/admin/settings/currency_sync", map[string]string{"value": string(cfg)}, nil)
	if status != http.StatusOK {
		status, body, _ = a.raw(http.MethodPost, "/admin/settings", map[string]string{"key": "currency_sync", "value": string(cfg)}, nil)
	}
	if status != http.StatusOK && status != http.StatusCreated {
		t.Fatalf("save currency_sync = %d %s", status, truncate(body))
	}
	var synced struct {
		Rates int `json:"rates"`
	}
	a.call(t, http.MethodPost, "/admin/currency/sync", nil, http.StatusOK, &synced)
	if synced.Rates < 3 {
		t.Errorf("synced rates = %d, want RUB, USD and JPY", synced.Rates)
	}
	var st struct {
		SyncAt *string  `json:"currency_sync_at"`
		Stale  bool     `json:"currency_stale"`
		NoRate []string `json:"currencies_without_rate"`
	}
	a.call(t, http.MethodGet, "/admin/status", nil, http.StatusOK, &st)
	if st.SyncAt == nil || st.Stale {
		t.Errorf("status after sync: sync_at=%v stale=%v", st.SyncAt, st.Stale)
	}

	ratio := func() float64 {
		rub := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-rub", false)})
		expectStatus(t, rub, http.StatusOK)
		usd := api(t, apiCall{Path: "/v1/chat/completions", Key: key.Key, Body: chatBody("e2e-ok-usd", false)})
		expectStatus(t, usd, http.StatusOK)
		rubCost := a.waitLog(t, rub.ID).Cost
		usdCost := a.waitLog(t, usd.ID).Cost
		if usdCost == 0 {
			t.Fatal("USD model cost is 0")
		}
		return rubCost / usdCost
	}
	if got := ratio(); math.Abs(got-1.0/90) > 0.0005 {
		t.Errorf("RUB/USD cost ratio = %v, want 1/90 (provider currency inherited and CBR rate applied)", got)
	}

	up.SetCBR([]byte("<html>maintenance</html>"))
	status, _, _ = a.raw(http.MethodPost, "/admin/currency/sync", nil, nil)
	if status == http.StatusOK {
		t.Error("garbage XML reported a successful sync")
	}
	up.SetCBR(cbrFixture)
	if got := ratio(); math.Abs(got-1.0/90) > 0.0005 {
		t.Errorf("after a failed sync the ratio = %v; old rates must stay", got)
	}
}
