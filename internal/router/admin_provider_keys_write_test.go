package router_test

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func providerKeyByID(t *testing.T, body string, providerID, keyID int64) map[string]any {
	t.Helper()
	var payload struct {
		Data []struct {
			ID   int64            `json:"ID"`
			Keys []map[string]any `json:"Keys"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode providers: %v", err)
	}
	for _, provider := range payload.Data {
		if provider.ID != providerID {
			continue
		}
		for _, key := range provider.Keys {
			if int64(key["ID"].(float64)) == keyID {
				return key
			}
		}
	}
	return nil
}

func TestAdminProviderKeyQuotaWindowOverflowIsRejected(t *testing.T) {
	f, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	ctx := t.Context()

	var before sql.NullString
	if err := f.db.QueryRowContext(ctx, `SELECT quota_config_json FROM provider_keys WHERE id = 10`).Scan(&before); err != nil {
		t.Fatalf("read quota: %v", err)
	}

	status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/providers/1/keys/10/quota",
		`{"requests":100,"tokens":0,"window_seconds":9223372037}`, cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("overflow quota = %d %s, want 400", status, body)
	}

	var after sql.NullString
	if err := f.db.QueryRowContext(ctx, `SELECT quota_config_json FROM provider_keys WHERE id = 10`).Scan(&after); err != nil {
		t.Fatalf("read quota after overflow: %v", err)
	}
	if after != before {
		t.Errorf("quota changed after a rejected update: %v -> %v", before, after)
	}

	if status, body := adminGet(t, srv, "/admin/providers"); status != http.StatusOK {
		t.Fatalf("providers after rejected quota = %d %s", status, body)
	}
}

func TestAdminProviderKeyCRUDQuotaAndPause(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/keys", `{
		"name":"secondary","api_key":"sk-second","weight":2,
		"quota_requests":10,"quota_window_seconds":3600
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create key = %d %s", status, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create body = %s, %v", body, err)
	}

	_, providersBody := adminGet(t, srv, "/admin/providers")
	key := providerKeyByID(t, providersBody, 1, created.ID)
	if key == nil || key["Status"] != "active" || key["Weight"].(float64) != 2 || key["KeyHint"] != "[set]" {
		t.Errorf("created key = %+v", key)
	}
	if strings.Contains(providersBody, "sk-second") {
		t.Errorf("raw key leaked into the admin response")
	}

	if status, body := adminJSONRequest(t, srv.URL, http.MethodPatch, "/admin/providers/1/keys/"+strconv.FormatInt(created.ID, 10), `{"active":false}`, cookie); status != http.StatusOK {
		t.Fatalf("pause = %d %s", status, body)
	}
	_, providersBody = adminGet(t, srv, "/admin/providers")
	if key := providerKeyByID(t, providersBody, 1, created.ID); key == nil || key["Status"] != "disabled" {
		t.Errorf("paused key = %+v", key)
	}

	if status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/providers/1/keys/"+strconv.FormatInt(created.ID, 10)+"/quota", `{"requests":20,"tokens":1000,"window_seconds":7200}`, cookie); status != http.StatusOK {
		t.Fatalf("quota = %d %s", status, body)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodPatch, "/admin/providers/1/keys/"+strconv.FormatInt(created.ID, 10), `{"active":true}`, cookie); status != http.StatusOK {
		t.Fatalf("resume = %d %s", status, body)
	}
	if status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/providers/1/keys/"+strconv.FormatInt(created.ID, 10), `{"name":"secondary-2","weight":1,"quota_requests":20,"quota_tokens":1000,"quota_window_seconds":7200}`, cookie); status != http.StatusOK {
		t.Fatalf("update = %d %s", status, body)
	}
	_, providersBody = adminGet(t, srv, "/admin/providers")
	key = providerKeyByID(t, providersBody, 1, created.ID)
	if key == nil || key["Name"] != "secondary-2" || key["Status"] != "active" || key["KeyHint"] != "[set]" {
		t.Errorf("updated key = %+v", key)
	}
	if key["QuotaRequests"].(float64) != 20 || key["QuotaTokens"].(float64) != 1000 || key["QuotaWindow"].(float64) != 7200 {
		t.Errorf("updated quota = %+v", key)
	}

	if status, body := adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/providers/1/keys/"+strconv.FormatInt(created.ID, 10), ``, cookie); status != http.StatusOK {
		t.Fatalf("delete = %d %s", status, body)
	}
	_, providersBody = adminGet(t, srv, "/admin/providers")
	if key := providerKeyByID(t, providersBody, 1, created.ID); key != nil {
		t.Errorf("deleted key still listed: %+v", key)
	}
}

func TestAdminProviderKeyRejectsTheRedactedPlaceholder(t *testing.T) {
	f, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	var before string
	if err := f.db.QueryRow(`SELECT api_key_or_token FROM provider_keys WHERE id = 10`).Scan(&before); err != nil {
		t.Fatalf("read key: %v", err)
	}
	status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/providers/1/keys/10",
		`{"name":"primary","api_key":"[redacted]","weight":1}`, cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("PUT with the placeholder = %d %s, want 400", status, body)
	}
	var after string
	if err := f.db.QueryRow(`SELECT api_key_or_token FROM provider_keys WHERE id = 10`).Scan(&after); err != nil {
		t.Fatalf("read key: %v", err)
	}
	if after != before {
		t.Error("the placeholder replaced the stored credential")
	}
}
