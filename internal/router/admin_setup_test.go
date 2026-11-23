package router_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/db"
)

func setupFixture(t *testing.T, auth *adminauth.Auth) (*fixture, *httptest.Server, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "setup.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	f := newFixture(fixtureOpts{admin: auth, db: conn})
	return f, f.server(t), conn
}

func setupToken(t *testing.T, auth *adminauth.Auth) string {
	t.Helper()
	token, _ := auth.SetupToken()
	if token == "" {
		t.Fatal("no setup token")
	}
	return token
}

func postSetup(t *testing.T, srv *httptest.Server, token, password string) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"token": token, "password": password})
	resp, err := http.Post(srv.URL+"/admin/setup", "application/json", strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("post setup: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func TestAdminSetupFlow(t *testing.T) {
	auth := adminauth.New(nil, []byte("test-signing-key"), time.Hour, time.Now)
	_, srv, conn := setupFixture(t, auth)

	resp, err := http.Get(srv.URL + "/admin/session")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	var session struct {
		Authenticated bool `json:"authenticated"`
		SetupRequired bool `json:"setup_required"`
		LoginEnabled  bool `json:"login_enabled"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&session); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	resp.Body.Close()
	if !session.SetupRequired || session.Authenticated || session.LoginEnabled {
		t.Fatalf("session = %+v", session)
	}

	page, err := http.Get(srv.URL + "/admin/setup?token=" + setupToken(t, auth))
	if err != nil {
		t.Fatalf("setup page: %v", err)
	}
	body, _ := io.ReadAll(page.Body)
	page.Body.Close()
	if page.StatusCode != http.StatusOK || !strings.Contains(string(body), `id="setup"`) {
		t.Fatalf("setup page = %d %s", page.StatusCode, body)
	}

	if resp := postSetup(t, srv, "wrong-token", "another-strong-pass"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", resp.StatusCode)
	}
	if resp := postSetup(t, srv, setupToken(t, auth), "short"); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("short password = %d, want 400", resp.StatusCode)
	}
	valid := setupToken(t, auth)
	resp = postSetup(t, srv, valid, "another-strong-pass")
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("setup = %d %s", resp.StatusCode, b)
	}
	cookies := resp.Cookies()
	if len(cookies) == 0 || cookies[0].Name != adminauth.CookieName {
		t.Fatalf("setup did not issue the admin cookie: %v", cookies)
	}
	if !auth.Configured() {
		t.Fatal("auth is not configured after setup")
	}

	var hash string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'admin_password_hash'`).Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Errorf("stored hash = %q", hash)
	}

	if resp := postSetup(t, srv, valid, "another-strong-pass"); resp.StatusCode != http.StatusConflict {
		t.Fatalf("second setup = %d, want 409", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/status", nil)
	req.AddCookie(cookies[0])
	statusResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	statusResp.Body.Close()
	if statusResp.StatusCode != http.StatusOK {
		t.Errorf("authenticated status = %d", statusResp.StatusCode)
	}
}

func TestExpiredSetupTokenIsReplaced(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	auth := adminauth.New(nil, []byte("test-signing-key"), time.Hour, func() time.Time { return now })
	_, srv, _ := setupFixture(t, auth)
	old := setupToken(t, auth)

	now = now.Add(31 * time.Minute)
	if resp := postSetup(t, srv, old, "another-strong-pass"); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired token = %d, want 401", resp.StatusCode)
	}
	page, err := http.Get(srv.URL + "/admin/setup")
	if err != nil {
		t.Fatalf("setup page: %v", err)
	}
	page.Body.Close()
	fresh := setupToken(t, auth)
	if fresh == old {
		t.Fatal("expired token was not replaced")
	}
	if resp := postSetup(t, srv, fresh, "another-strong-pass"); resp.StatusCode != http.StatusOK {
		t.Fatalf("fresh token = %d, want 200", resp.StatusCode)
	}
}

func TestSetupDisabledWhenPasswordExists(t *testing.T) {
	auth := adminauth.New([]byte("$2a$04$abcdefghijklmnopqrstuu"), []byte("test-signing-key"), time.Hour, time.Now)
	_, srv, _ := setupFixture(t, auth)
	if resp := postSetup(t, srv, "x", "another-strong-pass"); resp.StatusCode != http.StatusConflict {
		t.Fatalf("setup with configured password = %d, want 409", resp.StatusCode)
	}
}
