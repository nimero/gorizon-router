package router_test

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func modelsWithClientKey(t *testing.T, srvURL, rawKey string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srvURL+"/v1/models", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+rawKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("models request: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func clientKeyLimits(t *testing.T, srvURL string, cookie *http.Cookie) (rpd int64, ips []string, active bool) {
	t.Helper()
	_, body := adminJSONRequest(t, srvURL, http.MethodGet, "/admin/client-keys", "", cookie)
	var payload struct {
		Data []struct {
			Name       string   `json:"Name"`
			RPDLimit   int64    `json:"RPDLimit"`
			AllowedIPs []string `json:"AllowedIPs"`
			Active     bool     `json:"Active"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode client keys: %v", err)
	}
	for _, key := range payload.Data {
		if key.Name == "keep-limits" {
			return key.RPDLimit, key.AllowedIPs, key.Active
		}
	}
	t.Fatalf("keep-limits not found in %s", body)
	return 0, nil, false
}

func TestAdminClientKeyToggleKeepsLimitsAndAllowlist(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/client-keys", `{
		"name":"keep-limits","rpd_limit":7,"allowed_ips":["203.0.113.0/24"],"active":true
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("issue = %d %s", status, body)
	}
	var issued struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &issued); err != nil {
		t.Fatalf("decode issued: %v", err)
	}
	path := "/admin/client-keys/" + strconv.FormatInt(issued.ID, 10)

	status, body = adminJSONRequest(t, srv.URL, http.MethodPatch, path, `{"active":false}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("toggle = %d %s", status, body)
	}
	rpd, ips, active := clientKeyLimits(t, srv.URL, cookie)
	if rpd != 7 || len(ips) != 1 || ips[0] != "203.0.113.0/24" || active {
		t.Fatalf("after toggle rpd=%d ips=%v active=%v", rpd, ips, active)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, path, `{"name":"keep-limits","active":true}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("partial update = %d %s", status, body)
	}
	rpd, ips, active = clientKeyLimits(t, srv.URL, cookie)
	if rpd != 7 || len(ips) != 1 || ips[0] != "203.0.113.0/24" || !active {
		t.Fatalf("after partial update rpd=%d ips=%v active=%v", rpd, ips, active)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, path,
		`{"name":"keep-limits","allowed_ips":[],"rpd_limit":0,"active":true}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("clearing update = %d %s", status, body)
	}
	rpd, ips, active = clientKeyLimits(t, srv.URL, cookie)
	if rpd != 0 || len(ips) != 0 || !active {
		t.Fatalf("after clearing rpd=%d ips=%v active=%v", rpd, ips, active)
	}
}

func TestAdminClientKeyPartialUpdateKeepsUnspecifiedFields(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/client-keys", `{
		"name":"wide-app","allowed_models":["chat-model"],"allowed_ips":["10.0.0.0/8"],
		"rpm_limit":60,"rpd_limit":1000,"tpm_limit":200000,"budget_limit":25,
		"reset_period":"monthly","cache_enabled":true,"active":true
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("issue = %d %s", status, body)
	}
	var issued struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &issued); err != nil {
		t.Fatalf("decode issued: %v", err)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/client-keys/"+strconv.FormatInt(issued.ID, 10), `{"name":"renamed"}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("partial update = %d %s", status, body)
	}

	_, listBody := adminGet(t, srv, "/admin/client-keys")
	type keyRow struct {
		Name          string
		AllowedModels []string
		AllowedIPs    []string
		RPMLimit      int64
		RPDLimit      int64
		TPMLimit      int64
		BudgetLimit   float64
		ResetPeriod   string
		CacheEnabled  bool
		Active        bool
	}
	var payload struct {
		Data []keyRow `json:"data"`
	}
	if err := json.Unmarshal([]byte(listBody), &payload); err != nil {
		t.Fatalf("decode client keys: %v", err)
	}
	if len(payload.Data) < 2 {
		t.Fatalf("client keys = %+v", payload.Data)
	}
	var key *keyRow
	for i := range payload.Data {
		if payload.Data[i].Name == "renamed" {
			key = &payload.Data[i]
		}
	}
	if key == nil {
		t.Fatalf("renamed key missing: %+v", payload.Data)
	}
	if len(key.AllowedModels) != 1 || key.AllowedModels[0] != "chat-model" ||
		len(key.AllowedIPs) != 1 || key.AllowedIPs[0] != "10.0.0.0/8" ||
		key.RPMLimit != 60 || key.RPDLimit != 1000 || key.TPMLimit != 200000 || key.BudgetLimit != 25 ||
		key.ResetPeriod != "monthly" || !key.CacheEnabled || !key.Active {
		t.Fatalf("partial update changed fields: %+v", *key)
	}
}

func TestAdminClientKeyIssueUpdateAndRevoke(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)
	payload := `{
		"name":"new-app","allowed_models":["chat-model"],"rpm_limit":60,"tpm_limit":0,
		"budget_limit":10,"reset_period":"monthly","cache_enabled":true,"active":true
	}`

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/client-keys", payload, cookie)
	if status != http.StatusCreated {
		t.Fatalf("issue = %d %s", status, body)
	}
	var issued struct {
		ID     int64  `json:"id"`
		Key    string `json:"key"`
		Prefix string `json:"prefix"`
	}
	if err := json.Unmarshal([]byte(body), &issued); err != nil {
		t.Fatalf("decode issued: %v", err)
	}
	if !strings.HasPrefix(issued.Key, "sk-grzn-") || issued.Prefix == "" || issued.ID <= 0 {
		t.Fatalf("issued = %+v", issued)
	}

	_, listBody := adminGet(t, srv, "/admin/client-keys")
	if strings.Contains(listBody, issued.Key) {
		t.Errorf("client keys response leaked the raw key")
	}
	if !strings.Contains(listBody, issued.Prefix) || !strings.Contains(listBody, `"Name":"new-app"`) {
		t.Errorf("client keys list = %s", listBody)
	}

	if resp := modelsWithClientKey(t, srv.URL, issued.Key); resp.StatusCode != http.StatusOK {
		t.Fatalf("new key status = %d, want 200", resp.StatusCode)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/client-keys/"+strconv.FormatInt(issued.ID, 10), `{
		"name":"new-app","rpm_limit":60,"reset_period":"monthly","cache_enabled":true,"active":false
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("deactivate = %d %s", status, body)
	}
	if resp := modelsWithClientKey(t, srv.URL, issued.Key); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("deactivated key status = %d, want 401", resp.StatusCode)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/client-keys/"+strconv.FormatInt(issued.ID, 10), `{
		"name":"new-app","rpm_limit":60,"reset_period":"monthly","cache_enabled":true,"active":true
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("activate = %d %s", status, body)
	}
	if resp := modelsWithClientKey(t, srv.URL, issued.Key); resp.StatusCode != http.StatusOK {
		t.Errorf("reactivated key status = %d, want 200", resp.StatusCode)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/client-keys/"+strconv.FormatInt(issued.ID, 10)+"/reissue", `{}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("reissue = %d %s", status, body)
	}
	var reissued struct {
		Key    string `json:"key"`
		Prefix string `json:"prefix"`
	}
	if err := json.Unmarshal([]byte(body), &reissued); err != nil {
		t.Fatalf("decode reissued: %v", err)
	}
	if !strings.HasPrefix(reissued.Key, "sk-grzn-") || reissued.Key == issued.Key || reissued.Prefix == "" {
		t.Fatalf("reissued = %+v", reissued)
	}
	if resp := modelsWithClientKey(t, srv.URL, issued.Key); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("old key after reissue = %d, want 401", resp.StatusCode)
	}
	if resp := modelsWithClientKey(t, srv.URL, reissued.Key); resp.StatusCode != http.StatusOK {
		t.Errorf("reissued key status = %d, want 200", resp.StatusCode)
	}
	_, listBody = adminGet(t, srv, "/admin/client-keys")
	if strings.Contains(listBody, reissued.Key) || !strings.Contains(listBody, reissued.Prefix) {
		t.Errorf("client keys list after reissue = %s", listBody)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/client-keys/"+strconv.FormatInt(issued.ID, 10), ``, cookie)
	if status != http.StatusOK {
		t.Fatalf("delete = %d %s", status, body)
	}
	if resp := modelsWithClientKey(t, srv.URL, reissued.Key); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("deleted key status = %d, want 401", resp.StatusCode)
	}
}
