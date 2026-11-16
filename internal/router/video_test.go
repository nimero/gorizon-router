package router_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/videotask"
)

func testVideoStore(t *testing.T) *videotask.Store {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "video.db"))
	if err != nil {
		t.Fatalf("open video db: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate video db: %v", err)
	}
	seed := []string{
		`INSERT INTO providers (id, name, type, base_url) VALUES (1, 'p', 'openai', 'https://api.example')`,
		`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (1, 1, 'k', 'sk-test')`,
		`INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (1, 'app', 'hash-1', 'sk-grzn-test')`,
		`INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (999, 'other', 'hash-999', 'sk-grzn-other')`,
	}
	for _, query := range seed {
		if _, err := conn.Exec(query); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	return videotask.NewStore(conn)
}

func TestVideoCreateStoresMappingAndStatusPollsIt(t *testing.T) {
	var createCalls, statusCalls atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			createCalls.Add(1)
			if got := r.Header.Get("Authorization"); got != "Bearer video-key" {
				t.Errorf("create auth = %q", got)
			}
			w.Write([]byte(`{"id":"up-1","status":"queued"}`))
		case http.MethodGet:
			statusCalls.Add(1)
			if r.URL.Path != "/v1/video/generations/up-1" {
				t.Errorf("status path = %q", r.URL.Path)
			}
			w.Write([]byte(`{"id":"up-1","status":"done","url":"https://cdn/v.mp4"}`))
		}
	}))
	defer upstream.Close()

	store := testVideoStore(t)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "video-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "video-key")},
		video:     store,
	})
	srv := f.server(t)

	created := f.request(t, "POST", srv.URL+"/v1/video/generations",
		strings.NewReader(`{"model":"video-model","prompt":"waves"}`), "application/json")
	if created.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d", created.StatusCode)
	}
	readBody(t, created)

	task, ok, err := store.Get(context.Background(), "up-1")
	if err != nil || !ok {
		t.Fatalf("mapping missing: ok=%v err=%v", ok, err)
	}
	if task.ProviderID != 1 || task.ProviderKeyID != 1 || task.ClientKeyID != f.client.ID {
		t.Errorf("task = %+v", task)
	}

	polled := f.request(t, "GET", srv.URL+"/v1/video/generations/up-1", nil, "")
	body := readBody(t, polled)
	if polled.StatusCode != http.StatusOK || !strings.Contains(body, "done") {
		t.Fatalf("status = %d body = %q", polled.StatusCode, body)
	}
	if createCalls.Load() != 1 || statusCalls.Load() != 1 {
		t.Errorf("calls create=%d status=%d, want 1/1", createCalls.Load(), statusCalls.Load())
	}
}

func TestVideoStatusHidesTasksOfOtherClients(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":"done"}`))
	}))
	defer upstream.Close()

	store := testVideoStore(t)
	store.Save(context.Background(), videotask.Task{
		ID: "foreign", ClientKeyID: 999, ProviderID: 1, ProviderKeyID: 1, UpstreamTaskID: "foreign",
	})

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{key(1, 1, "video-key")},
		video:     store,
	})
	srv := f.server(t)

	resp := f.request(t, "GET", srv.URL+"/v1/video/generations/foreign", nil, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("foreign task status = %d, want 404", resp.StatusCode)
	}
	io.Copy(io.Discard, resp.Body)

	resp = f.request(t, "GET", srv.URL+"/v1/video/generations/missing", nil, "")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("missing task status = %d, want 404", resp.StatusCode)
	}
}
