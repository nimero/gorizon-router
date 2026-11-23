package router_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestAdminMutationsRejectCrossOriginAndNonJSON(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/admin/settings",
		strings.NewReader(`{"key":"audit_cors","value":"x"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	req.AddCookie(cookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("cross-origin request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin mutation = %d, want 403", resp.StatusCode)
	}

	req, err = http.NewRequest(http.MethodPost, srv.URL+"/admin/settings",
		strings.NewReader(`{"key":"audit_text","value":"x"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "text/plain")
	req.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("text/plain request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain mutation = %d, want 415", resp.StatusCode)
	}

	// A bodyless POST arrives with ContentLength -1 through a proxy and must
	// still pass the media-type guard.
	req, err = http.NewRequest(http.MethodPost, srv.URL+"/admin/proxy-pools/999/ping", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(cookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("bodyless request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusUnsupportedMediaType {
		t.Error("bodyless POST was rejected as a non-JSON request")
	}
}

func TestAdminSettingRejectsRedactedPlaceholder(t *testing.T) {
	f, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/settings", `{"key":"upstream_api_key","value":"real-secret"}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create = %d %s", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/settings/upstream_api_key", `{"value":"[redacted]"}`, cookie)
	if status != http.StatusBadRequest || !strings.Contains(body, "redacted_value") {
		t.Fatalf("redacted update = %d %s, want 400 redacted_value", status, body)
	}
	var stored string
	if err := f.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, "upstream_api_key").Scan(&stored); err != nil {
		t.Fatalf("read setting: %v", err)
	}
	if stored != "real-secret" {
		t.Errorf("stored value = %q, want the previous secret", stored)
	}
}

func TestAdminPasswordChangeRequiresCurrentPassword(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/password", `{"new_password":"another-strong-pass"}`, cookie)
	if status != http.StatusForbidden {
		t.Fatalf("missing current password = %d %s, want 403", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/password", `{"current_password":"wrong","new_password":"another-strong-pass"}`, cookie)
	if status != http.StatusForbidden || !strings.Contains(body, "invalid_password") {
		t.Fatalf("wrong current password = %d %s, want 403 invalid_password", status, body)
	}
	longPassword := strings.Repeat("a", 73)
	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/password",
		`{"current_password":"hunter2","new_password":"`+longPassword+`"}`, cookie)
	if status != http.StatusBadRequest {
		t.Fatalf("oversized password = %d %s, want 400", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/password",
		`{"current_password":"hunter2","new_password":"another-strong-pass"}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("password change = %d %s, want 200", status, body)
	}
}

func TestAdminSettingsCRUDAndPasswordChange(t *testing.T) {
	_, srv := adminResourceFixture(t)
	cookie := loginCookie(t, srv)

	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/settings", `{"key":"cache_ttl_seconds","value":"3600"}`, cookie); status != http.StatusCreated {
		t.Errorf("create setting = %d", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/settings", `{"key":"cache_ttl_seconds","value":"7200"}`, cookie); status != http.StatusBadRequest {
		t.Errorf("duplicate setting = %d, want 400", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/settings/cache_ttl_seconds", `{"value":"7200"}`, cookie); status != http.StatusOK {
		t.Errorf("update setting = %d", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/settings/currency", `{"value":"{\"base\":\"\"}"}`, cookie); status != http.StatusBadRequest {
		t.Errorf("invalid currency = %d, want 400", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/settings", `{"key":"admin_jwt_secret","value":"x"}`, cookie); status != http.StatusForbidden {
		t.Errorf("reserved setting = %d, want 403", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/settings", `{"key":"admin_session_epoch","value":"0"}`, cookie); status != http.StatusForbidden {
		t.Errorf("session epoch setting = %d, want 403", status)
	}
	if status, _ := adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/settings/cache_ttl_seconds", ``, cookie); status != http.StatusOK {
		t.Errorf("delete setting = %d", status)
	}
	_, settingsBody := adminGet(t, srv, "/admin/settings")
	if strings.Contains(settingsBody, "cache_ttl_seconds") {
		t.Errorf("deleted setting still listed: %s", settingsBody)
	}

	if status, body := adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/password", `{"current_password":"hunter2","new_password":"new-hunter2"}`, cookie); status != http.StatusOK {
		t.Fatalf("password change = %d %s", status, body)
	}
	oldLogin, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"hunter2"}`))
	if err != nil {
		t.Fatalf("old login: %v", err)
	}
	oldLogin.Body.Close()
	if oldLogin.StatusCode != http.StatusUnauthorized {
		t.Errorf("old password login = %d, want 401", oldLogin.StatusCode)
	}
	newLogin, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"new-hunter2"}`))
	if err != nil {
		t.Fatalf("new login: %v", err)
	}
	newLogin.Body.Close()
	if newLogin.StatusCode != http.StatusOK {
		t.Errorf("new password login = %d, want 200", newLogin.StatusCode)
	}
}
