package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func putLanguage(t *testing.T, srv *httptest.Server, value string, cookie *http.Cookie) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPut, srv.URL+"/admin/settings/ui_language", strings.NewReader(`{"value":"`+value+`"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("put language: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode, readBody(t, resp)
}

func TestAdminLanguageSettingRoundTripsThroughTheSession(t *testing.T) {
	_, srv := adminResourceFixture(t)

	if status, _ := putLanguage(t, srv, "ru", nil); status != http.StatusUnauthorized {
		t.Errorf("anonymous language write = %d, want 401", status)
	}

	cookie := loginCookie(t, srv)
	if status, _ := putLanguage(t, srv, "de", cookie); status != http.StatusBadRequest {
		t.Errorf("invalid language = %d, want 400", status)
	}
	if status, body := putLanguage(t, srv, "ru", cookie); status != http.StatusOK || !strings.Contains(body, `"language":"ru"`) {
		t.Errorf("language write = %d %s", status, body)
	}

	sessionStatus, session := adminGet(t, srv, "/admin/session")
	if sessionStatus != http.StatusOK || !strings.Contains(session, `"language":"ru"`) {
		t.Errorf("session = %d %s", sessionStatus, session)
	}
	settingsStatus, settings := adminGet(t, srv, "/admin/settings")
	if settingsStatus != http.StatusOK || !strings.Contains(settings, `"Key":"ui_language"`) || !strings.Contains(settings, `"Value":"ru"`) {
		t.Errorf("settings = %d %s", settingsStatus, settings)
	}
}
