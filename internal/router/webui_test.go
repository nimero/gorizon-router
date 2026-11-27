package router_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/domain"
)

func adminFixture(t *testing.T) (*fixture, *httptest.Server) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		admin:     adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
	})
	return f, f.server(t)
}

func loginCookie(t *testing.T, srv *httptest.Server) *http.Cookie {
	t.Helper()
	resp, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"hunter2"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	return resp.Cookies()[0]
}

func TestAdminUIIsServedFromTheBinary(t *testing.T) {
	_, srv := adminFixture(t)

	resp, err := http.Get(srv.URL + "/admin/")
	if err != nil {
		t.Fatalf("index: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	page := string(body)
	if resp.StatusCode != http.StatusOK || !strings.Contains(page, "GORIZON") {
		t.Fatalf("index status = %d, body missing the brand", resp.StatusCode)
	}
	for _, label := range []string{
		"01. OVERVIEW &amp; QUOTAS",
		"02. PROVIDERS &amp; KEYS",
		"03. SMART COMBOS",
		"04. CLIENT KEYS",
		"05. PROXY POOLS",
		"06. LOGS &amp; HISTORY",
		"07. SETTINGS",
	} {
		if !strings.Contains(page, label) {
			t.Errorf("index missing nav item %q", label)
		}
	}
	if strings.Index(page, "02. PROVIDERS") > strings.Index(page, "06. LOGS") {
		t.Error("logs come before providers in the menu")
	}
	if strings.Contains(page, "\u2014") {
		t.Errorf("index contains an em dash, which the design rules forbid")
	}
	if !strings.Contains(page, `data-i18n="nav.overview"`) || !strings.Contains(page, `data-lang="ru"`) {
		t.Errorf("index is missing the localization hooks")
	}
	if !strings.Contains(page, `id="drawer"`) || !strings.Contains(page, `data-i18n="providers.add"`) {
		t.Errorf("index is missing the CRUD drawer or the action header")
	}

	asset, err := http.Get(srv.URL + "/admin/app.css")
	if err != nil {
		t.Fatalf("asset: %v", err)
	}
	defer asset.Body.Close()
	if asset.StatusCode != http.StatusOK {
		t.Errorf("asset status = %d, want 200", asset.StatusCode)
	}
	if ct := asset.Header.Get("Content-Type"); !strings.Contains(ct, "text/css") {
		t.Errorf("asset content type = %q, want text/css", ct)
	}
	if cache := asset.Header.Get("Cache-Control"); !strings.Contains(cache, "no-cache") {
		t.Errorf("asset cache control = %q, want no-cache", cache)
	}

	modules := []string{
		"/admin/js/main.js",
		"/admin/js/i18n.js",
		"/admin/js/api.js",
		"/admin/js/state.js",
		"/admin/js/ui.js",
		"/admin/js/utils.js",
		"/admin/js/ws.js",
		"/admin/js/views/overview.js",
		"/admin/js/views/logs.js",
		"/admin/js/views/providers.js",
		"/admin/js/views/providers-shared.js",
		"/admin/js/views/providers-modal.js",
		"/admin/js/views/combos.js",
		"/admin/js/views/keys.js",
		"/admin/js/views/proxies.js",
		"/admin/js/views/settings.js",
	}
	var code strings.Builder
	for _, path := range modules {
		script, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("script %s: %v", path, err)
		}
		js, readErr := io.ReadAll(script.Body)
		script.Body.Close()
		if readErr != nil {
			t.Fatalf("read script %s: %v", path, readErr)
		}
		if script.StatusCode != http.StatusOK {
			t.Errorf("script %s status = %d, want 200", path, script.StatusCode)
			continue
		}
		if ct := script.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
			t.Errorf("script %s content type = %q", path, ct)
		}
		code.Write(js)
	}
	source := code.String()
	for _, path := range []string{"/admin/providers", "/admin/combos", "/admin/client-keys", "/admin/proxies", "/admin/settings", "/admin/settings/ui_language", "/admin/password", "/admin/proxy-pools"} {
		if !strings.Contains(source, path) {
			t.Errorf("script does not call %s", path)
		}
	}
	if !strings.Contains(source, "ОБЗОР И КВОТЫ") || !strings.Contains(source, "ui_language") {
		t.Errorf("script is missing the Russian dictionary or the language setting")
	}
	if strings.Contains(source, "\u2014") {
		t.Errorf("script contains an em dash, which the design rules forbid")
	}
}

func TestAdminStatusRequiresSessionAndReportsTelemetry(t *testing.T) {
	_, srv := adminFixture(t)

	unauthorized, err := http.Get(srv.URL + "/admin/status")
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	unauthorized.Body.Close()
	if unauthorized.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want 401", unauthorized.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/status", nil)
	req.AddCookie(loginCookie(t, srv))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("authorized status: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorized status = %d", resp.StatusCode)
	}

	var status struct {
		Version      string `json:"version"`
		Models       int    `json:"models"`
		Combos       int    `json:"combos"`
		RSS          int64  `json:"rss_bytes"`
		Uptime       int64  `json:"uptime_seconds"`
		ProxiesAlive int    `json:"proxies_alive"`
		ProxiesTotal int    `json:"proxies_total"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if status.Models != 1 || status.Version == "" || status.RSS <= 0 {
		t.Errorf("status = %+v", status)
	}
}
