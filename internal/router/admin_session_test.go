package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
)

func adminStatusWithCookie(t *testing.T, srv *httptest.Server, cookie *http.Cookie) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/admin/status", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("status request: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func loginWithPassword(t *testing.T, srv *httptest.Server, password string) *http.Cookie {
	t.Helper()
	resp, err := http.Post(srv.URL+"/admin/login", "application/json",
		strings.NewReader(`{"password":"`+password+`"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gorizon_admin" {
			return cookie
		}
	}
	t.Fatal("login did not set the admin cookie")
	return nil
}

func TestLoginCookieIsSecureWhenConfigured(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	f := newFixture(fixtureOpts{
		admin:        adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		cookieSecure: true,
	})
	srv := f.server(t)

	resp, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"hunter2"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	resp.Body.Close()
	for _, cookie := range resp.Cookies() {
		if cookie.Name == "gorizon_admin" {
			if !cookie.Secure {
				t.Error("admin cookie is not Secure")
			}
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
				t.Errorf("admin cookie flags = HttpOnly:%v SameSite:%v", cookie.HttpOnly, cookie.SameSite)
			}
			return
		}
	}
	t.Fatal("login did not set the admin cookie")
}

func TestAdminPasswordChangeRevokesOldSessions(t *testing.T) {
	f, srv := adminResourceFixture(t)
	oldCookie := loginWithPassword(t, srv, "hunter2")
	if status := adminStatusWithCookie(t, srv, oldCookie); status != http.StatusOK {
		t.Fatalf("old cookie before change = %d, want 200", status)
	}

	req, err := http.NewRequest(http.MethodPut, srv.URL+"/admin/password",
		strings.NewReader(`{"current_password":"hunter2","new_password":"new-strong-pass-1"}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(oldCookie)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("password change: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("password change = %d", resp.StatusCode)
	}

	if status := adminStatusWithCookie(t, srv, oldCookie); status != http.StatusUnauthorized {
		t.Errorf("old cookie after password change = %d, want 401", status)
	}
	var epoch string
	if err := f.db.QueryRow(`SELECT value FROM settings WHERE key = 'admin_session_epoch'`).Scan(&epoch); err != nil {
		t.Fatalf("read session epoch: %v", err)
	}
	if epoch != "1" {
		t.Errorf("session epoch = %q, want 1", epoch)
	}

	newCookie := loginWithPassword(t, srv, "new-strong-pass-1")
	if status := adminStatusWithCookie(t, srv, newCookie); status != http.StatusOK {
		t.Errorf("new cookie = %d, want 200", status)
	}

	req, err = http.NewRequest(http.MethodPost, srv.URL+"/admin/logout", nil)
	if err != nil {
		t.Fatalf("new logout request: %v", err)
	}
	req.AddCookie(newCookie)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("logout = %d", resp.StatusCode)
	}
	if status := adminStatusWithCookie(t, srv, newCookie); status != http.StatusUnauthorized {
		t.Errorf("cookie after logout = %d, want 401", status)
	}
}
