//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// These tests change the admin password, exhaust the login throttle or may
// leave the body budget drained, so they run after every other scenario (Go
// runs files in name order).

// TestZYChunkedBodiesReleaseTheirBudget sends JSON bodies without
// Content-Length. Every request must give back what it booked; with an 8 MB
// budget a leak turns into 503 server_busy within a few requests.
func TestZYChunkedBodiesReleaseTheirBudget(t *testing.T) {
	a := newAdmin(t, adminPassword)
	a.provider(t, providerSpec{Name: "e2e-chunked", Keys: []string{"sk-chunked"},
		Models: []modelSpec{{ID: "e2e-ok-chunked", Currency: "USD"}}})
	key := a.clientKey(t, map[string]any{"name": "chunked"})

	payload, err := json.Marshal(map[string]any{"model": "e2e-ok-chunked",
		"messages": []map[string]string{{"role": "user", "content": strings.Repeat("a", 1<<20)}}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		req, err := http.NewRequest(http.MethodPost, gz.base+"/v1/chat/completions",
			io.MultiReader(bytes.NewReader(payload)))
		if err != nil {
			t.Fatal(err)
		}
		req.ContentLength = -1
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+key.Key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("chunked request %d = %d %s: the body budget leaks", i+1, resp.StatusCode, truncate(body))
		}
	}
}

// TestZYSecureCookieBehindTrustedProxy logs in the way nginx on loopback
// forwards an HTTPS browser: the session cookie must be Secure.
func TestZYSecureCookieBehindTrustedProxy(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, gz.base+"/admin/login",
		strings.NewReader(`{"password":"`+adminPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gorizon_admin" {
			if !cookie.Secure {
				t.Error("cookie is not Secure although a trusted proxy reported https")
			}
			return
		}
	}
	t.Fatalf("login = %d without a session cookie", resp.StatusCode)
}

func TestZZPasswordChange(t *testing.T) {
	a := newAdmin(t, adminPassword)
	const next = "e2e-admin-password-2"

	for _, c := range []struct {
		name string
		body map[string]string
		want int
	}{
		{"missing current", map[string]string{"new_password": next}, http.StatusForbidden},
		{"wrong current", map[string]string{"current_password": "nope-nope", "new_password": next}, http.StatusForbidden},
		{"too short", map[string]string{"current_password": adminPassword, "new_password": "short"}, http.StatusBadRequest},
	} {
		status, body, _ := a.raw(http.MethodPut, "/admin/password", c.body, nil)
		if status != c.want {
			t.Errorf("%s: status %d, want %d: %s", c.name, status, c.want, truncate(body))
		}
	}

	a.call(t, http.MethodPut, "/admin/password",
		map[string]string{"current_password": adminPassword, "new_password": next}, http.StatusOK, nil)

	if _, status, _ := tryAdmin(adminPassword); status != http.StatusUnauthorized {
		t.Errorf("old password login = %d, want 401", status)
	}
	b := newAdmin(t, next)
	b.call(t, http.MethodPut, "/admin/password",
		map[string]string{"current_password": next, "new_password": adminPassword}, http.StatusOK, nil)
}

func TestZZLoginThrottle(t *testing.T) {
	limited := false
	for i := 0; i < 40; i++ {
		_, status, err := tryAdmin("wrong-password-for-throttle")
		if err != nil {
			t.Fatal(err)
		}
		if status == http.StatusTooManyRequests {
			limited = true
			break
		}
		if status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status %d", i, status)
		}
	}
	if !limited {
		t.Error("40 wrong passwords never returned 429")
	}
}
