package router_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/totp"
)

func totpCode(t *testing.T, secret string, offset int64) string {
	t.Helper()
	code, err := totp.Code(secret, totp.Step(time.Now())+offset)
	if err != nil {
		t.Fatalf("code: %v", err)
	}
	return code
}

func postLogin(t *testing.T, srv *httptest.Server, code string) (int, string) {
	t.Helper()
	return adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/login",
		`{"password":"hunter2","code":"`+code+`"}`, nil)
}

// enableTOTP confirms with the previous step, leaving the current and next steps
// unused for the caller.
func enableTOTP(t *testing.T, srv *httptest.Server, cookie *http.Cookie) (string, []string) {
	t.Helper()
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/2fa/setup", `{"password":"hunter2"}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("setup = %d %s", status, body)
	}
	var setup struct{ Secret, URI, QR string }
	if err := json.Unmarshal([]byte(body), &setup); err != nil {
		t.Fatalf("decode setup: %v", err)
	}
	if !strings.HasPrefix(setup.URI, "otpauth://totp/") || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
		t.Fatalf("setup payload = %q %.30q", setup.URI, setup.QR)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/2fa/enable",
		`{"code":"`+totpCode(t, setup.Secret, -1)+`"}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("enable = %d %s", status, body)
	}
	var enabled struct {
		Codes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal([]byte(body), &enabled); err != nil {
		t.Fatalf("decode enable: %v", err)
	}
	return setup.Secret, enabled.Codes
}

func TestAdminLoginRequiresTheSecondFactor(t *testing.T) {
	_, srv := adminResourceFixture(t)
	old := loginCookie(t, srv)
	secret, recovery := enableTOTP(t, srv, old)

	if got := adminStatusWithCookie(t, srv, old); got != http.StatusUnauthorized {
		t.Errorf("a session opened without the second factor answered %d", got)
	}
	if status, body := postLogin(t, srv, ""); status != http.StatusUnauthorized || !strings.Contains(body, "totp_required") {
		t.Fatalf("password only = %d %s", status, body)
	}
	if status, body := postLogin(t, srv, "abcdef"); status != http.StatusUnauthorized || !strings.Contains(body, "invalid_totp") {
		t.Fatalf("wrong code = %d %s", status, body)
	}
	code := totpCode(t, secret, 0)
	if status, body := postLogin(t, srv, code); status != http.StatusOK {
		t.Fatalf("login with code = %d %s", status, body)
	}
	if status, _ := postLogin(t, srv, code); status != http.StatusUnauthorized {
		t.Errorf("a replayed code logged in: %d", status)
	}
	if status, body := postLogin(t, srv, recovery[0]); status != http.StatusOK {
		t.Fatalf("login with recovery code = %d %s", status, body)
	}
	if status, _ := postLogin(t, srv, recovery[0]); status != http.StatusUnauthorized {
		t.Errorf("a recovery code worked twice: %d", status)
	}
}

func TestAdminTOTPSecretStaysOutOfSettings(t *testing.T) {
	_, srv := adminResourceFixture(t)
	secret, _ := enableTOTP(t, srv, loginCookie(t, srv))
	status, body := postLogin(t, srv, totpCode(t, secret, 0))
	if status != http.StatusOK {
		t.Fatalf("login = %d %s", status, body)
	}
	cookie := loginWithCode(t, srv, totpCode(t, secret, 1))

	status, body = adminJSONRequest(t, srv.URL, http.MethodGet, "/admin/settings", "", cookie)
	if status != http.StatusOK || strings.Contains(body, "admin_totp") || strings.Contains(body, secret) {
		t.Errorf("settings list = %d %s", status, body)
	}
	status, body = adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/settings/admin_totp", "", cookie)
	if status == http.StatusOK {
		t.Errorf("the settings API deleted the second factor: %s", body)
	}
}

func loginWithCode(t *testing.T, srv *httptest.Server, code string) *http.Cookie {
	t.Helper()
	resp, err := http.Post(srv.URL+"/admin/login", "application/json",
		strings.NewReader(`{"password":"hunter2","code":"`+code+`"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gorizon_admin" {
			return cookie
		}
	}
	t.Fatalf("login = %d without a cookie", resp.StatusCode)
	return nil
}

func TestAdminTOTPDisableNeedsPasswordAndCode(t *testing.T) {
	_, srv := adminResourceFixture(t)
	_, recovery := enableTOTP(t, srv, loginCookie(t, srv))
	cookie := loginWithCode(t, srv, recovery[0])

	for body, want := range map[string]int{
		`{"password":"wrong","code":"` + recovery[1] + `"}`: http.StatusForbidden,
		`{"password":"hunter2","code":""}`:                  http.StatusForbidden,
		`{"password":"hunter2","code":"000000x"}`:           http.StatusForbidden,
	} {
		if status, got := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/2fa/disable", body, cookie); status != want {
			t.Errorf("disable %s = %d %s, want %d", body, status, got, want)
		}
	}
	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/2fa/disable",
		`{"password":"hunter2","code":"`+recovery[1]+`"}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("disable = %d %s", status, body)
	}
	if status, body := postLogin(t, srv, ""); status != http.StatusOK {
		t.Fatalf("password login after disable = %d %s", status, body)
	}
}

func TestAdminTOTPGuessingLocks(t *testing.T) {
	_, srv := adminResourceFixture(t)
	secret, _ := enableTOTP(t, srv, loginCookie(t, srv))
	last := 0
	for range 6 {
		last, _ = postLogin(t, srv, "abcdef")
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("repeated wrong codes ended with %d, want 429", last)
	}
	if status, _ := postLogin(t, srv, totpCode(t, secret, 0)); status != http.StatusTooManyRequests {
		t.Errorf("a locked address logged in: %d", status)
	}
}
