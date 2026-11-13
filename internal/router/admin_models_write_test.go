package router_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
)

func modelFixture(t *testing.T, baseURL string) (*fixture, *httptest.Server) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "models.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	exec(`INSERT INTO providers (id, name, type, base_url) VALUES (1, 'openai', 'openai', ?)`, baseURL)
	exec(`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token, weight, status) VALUES (1, 1, 'primary', 'sk-sync', 1, 'active')`)
	exec(`INSERT INTO models (id, provider_id, model_id, modality) VALUES (1, 1, 'gpt-4o', 'chat')`)

	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{{ID: 1, Name: "openai", Type: "openai", BaseURL: baseURL, KeyRotation: domain.RotationRoundRobin}},
		models:    []domain.Model{model(1, 1, "gpt-4o", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "sk-sync")},
		admin:     adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
		db:        conn,
	})
	return f, f.server(t)
}

func TestAdminModelCRUDSyncsFromTheUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("sync path = %s, want /v1/models", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-sync" {
			t.Errorf("sync auth = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"data":[{"id":"gpt-4o"},{"id":"gpt-4.1","architecture":{"input_modalities":["text","image"],"output_modalities":["text"]}}]}`))
	}))
	defer upstream.Close()

	_, srv := modelFixture(t, upstream.URL)
	cookie := loginCookie(t, srv)

	status, body := adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models/sync", `{}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("sync = %d %s", status, body)
	}
	var synced struct {
		Added int `json:"added"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(body), &synced); err != nil || synced.Added != 1 || synced.Total != 2 {
		t.Errorf("sync = %+v, %v, body %s", synced, err, body)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPost, "/admin/providers/1/models", `{
		"model_id":"gpt-4.1-mini","modality":"chat","modalities":["chat","image"],"currency":"USD","enabled":true
	}`, cookie)
	if status != http.StatusCreated {
		t.Fatalf("create model = %d %s", status, body)
	}
	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &created); err != nil || created.ID <= 0 {
		t.Fatalf("create body = %s, %v", body, err)
	}

	status, body = adminJSONRequest(t, srv.URL, http.MethodPut, "/admin/providers/1/models/"+strconv.FormatInt(created.ID, 10), `{
		"model_id":"gpt-4.1-mini","alias":"mini","modality":"chat","modalities":["chat"],"currency":"USD","enabled":false
	}`, cookie)
	if status != http.StatusOK {
		t.Fatalf("update model = %d %s", status, body)
	}

	_, providersBody := adminGet(t, srv, "/admin/providers")
	if !strings.Contains(providersBody, `"Alias":"mini"`) || !strings.Contains(providersBody, `"ModelID":"gpt-4.1"`) || !strings.Contains(providersBody, `"Modalities":["chat","image"]`) {
		t.Errorf("models after sync/update = %s", providersBody)
	}

	if status, body = adminJSONRequest(t, srv.URL, http.MethodDelete, "/admin/providers/1/models/"+strconv.FormatInt(created.ID, 10), ``, cookie); status != http.StatusOK {
		t.Fatalf("delete model = %d %s", status, body)
	}
}
