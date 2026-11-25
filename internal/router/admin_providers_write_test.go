package router_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func adminJSONRequest(t *testing.T, srv string, method, path, body string, cookie *http.Cookie) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, srv+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, readBody(t, resp)
}

func TestAdminProviderCurrencyValidation(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers",
		`{"name":"cur","type":"custom","base_url":"https://cur.example","price_currency":"rubles"}`, cookie)
	if status != http.StatusBadRequest || !strings.Contains(body, "invalid_currency") {
		t.Fatalf("invalid currency = %d %s", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers",
		`{"name":"cur","type":"custom","base_url":"https://cur.example","price_currency":"rub"}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("valid currency = %d %s", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/providers", ``, cookie)
	if status != http.StatusOK || !strings.Contains(body, `"PriceCurrency":"RUB"`) {
		t.Errorf("providers = %d %s", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models",
		`{"model_id":"bad-currency","modality":"chat","currency":"US"}`, cookie)
	if status != http.StatusBadRequest || !strings.Contains(body, "invalid_currency") {
		t.Errorf("invalid model currency = %d %s", status, body)
	}
}

func TestAdminProviderCRUDAndInlinePatch(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers", `{"name":"x"}`, nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous create = %d, want 401", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers", `{"name":"bad","type":"custom","base_url":"not-a-url"}`, cookie); status != http.StatusBadRequest {
		t.Errorf("bad base url = %d, want 400", status)
	}

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers", `{
		"name":"gemini","type":"gemini","base_url":"https://generativelanguage.googleapis.com",
		"proxy_pool_id":1,"kill_switch":true,"key_rotation":"least_used","auto_sync_models":true,
		"enabled":true,"auth_scheme":"x-goog-api-key"
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create = %d %s", status, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create body = %s, %v", body, err)
	}

	_, providersBody := adminGet(t, srv, "/admin/providers")
	var providers struct {
		Data []struct {
			ID          int64  `json:"ID"`
			Name        string `json:"Name"`
			AuthScheme  string `json:"AuthScheme"`
			KillSwitch  bool   `json:"KillSwitch"`
			Enabled     bool   `json:"Enabled"`
			KeyRotation string `json:"KeyRotation"`
			ProxyPoolID *int64 `json:"ProxyPoolID"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(providersBody), &providers); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	var gemini *struct {
		ID          int64  `json:"ID"`
		Name        string `json:"Name"`
		AuthScheme  string `json:"AuthScheme"`
		KillSwitch  bool   `json:"KillSwitch"`
		Enabled     bool   `json:"Enabled"`
		KeyRotation string `json:"KeyRotation"`
		ProxyPoolID *int64 `json:"ProxyPoolID"`
	}
	for i := range providers.Data {
		if providers.Data[i].ID == created.ID {
			gemini = &providers.Data[i]
		}
	}
	if gemini == nil || gemini.Name != "gemini" || gemini.AuthScheme != "x-goog-api-key" || !gemini.KillSwitch || !gemini.Enabled || gemini.KeyRotation != "least_used" {
		t.Errorf("created provider = %+v", gemini)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPatch, "/admin/providers/"+strconv.FormatInt(created.ID, 10), `{
		"kill_switch":true,"proxy_pool_id":0
	}`, cookie)
	if status != http.StatusBadRequest {
		t.Errorf("kill switch without pool = %d %s, want 400", status, body)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPatch, "/admin/providers/"+strconv.FormatInt(created.ID, 10), `{
		"enabled":false,"kill_switch":false,"key_rotation":"round_robin","proxy_pool_id":0
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("patch = %d %s", status, body)
	}
	_, providersBody = adminGet(t, srv, "/admin/providers")
	if err := json.Unmarshal([]byte(providersBody), &providers); err != nil {
		t.Fatalf("decode patched providers: %v", err)
	}
	for i := range providers.Data {
		if providers.Data[i].ID == created.ID {
			if providers.Data[i].Enabled || providers.Data[i].KillSwitch || providers.Data[i].KeyRotation != "round_robin" || providers.Data[i].ProxyPoolID != nil {
				t.Errorf("patched provider = %+v", providers.Data[i])
			}
		}
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/providers/"+strconv.FormatInt(created.ID, 10), ``, cookie)
	if status != http.StatusOK {
		t.Fatalf("delete = %d %s", status, body)
	}
	_, providersBody = adminGet(t, srv, "/admin/providers")
	if strings.Contains(providersBody, `"Name":"gemini"`) {
		t.Errorf("deleted provider still listed: %s", providersBody)
	}
}
