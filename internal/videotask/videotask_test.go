package videotask_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/videotask"
)

func testStore(t *testing.T) (*videotask.Store, *sql.DB) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "video.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	seed := []string{
		`INSERT INTO providers (id, name, type, base_url) VALUES (2, 'p', 'openai', 'https://api.example')`,
		`INSERT INTO provider_keys (id, provider_id, name, api_key_or_token) VALUES (3, 2, 'k', 'sk-test')`,
		`INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (7, 'app', 'hash-7', 'sk-grzn-test')`,
		`INSERT INTO client_keys (id, name, key_hash, key_prefix) VALUES (8, 'other', 'hash-8', 'sk-grzn-other')`,
	}
	for _, query := range seed {
		if _, err := conn.Exec(query); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
	}
	return videotask.NewStore(conn), conn
}

func TestSaveDoesNotReassignTaskToAnotherClient(t *testing.T) {
	store, _ := testStore(t)
	ctx := context.Background()
	created := time.Unix(1_700_000_000, 0).UTC()

	if err := store.Save(ctx, videotask.Task{
		ID: "shared-id", ClientKeyID: 7, ProviderID: 2, ProviderKeyID: 3,
		UpstreamTaskID: "up-1", CreatedAt: created,
	}); err != nil {
		t.Fatalf("Save(owner): %v", err)
	}
	if err := store.Save(ctx, videotask.Task{
		ID: "shared-id", ClientKeyID: 8, ProviderID: 2, ProviderKeyID: 3,
		UpstreamTaskID: "up-2", CreatedAt: created.Add(time.Second),
	}); err != nil {
		t.Fatalf("Save(other): %v", err)
	}

	task, ok, err := store.Get(ctx, "shared-id")
	if err != nil || !ok {
		t.Fatalf("Get = %v, %v", ok, err)
	}
	if task.ClientKeyID != 7 || task.UpstreamTaskID != "up-1" {
		t.Errorf("task = %+v, want the first owner unchanged", task)
	}
}

func TestDeletingClientKeyCascadesVideoTasks(t *testing.T) {
	store, conn := testStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, videotask.Task{
		ID: "task-cascade", ClientKeyID: 7, ProviderID: 2, ProviderKeyID: 3,
		UpstreamTaskID: "up-1", CreatedAt: time.Unix(1_700_000_000, 0).UTC(),
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if _, err := conn.Exec(`DELETE FROM client_keys WHERE id = 7`); err != nil {
		t.Fatalf("delete client key: %v", err)
	}
	if _, ok, err := store.Get(ctx, "task-cascade"); err != nil || ok {
		t.Errorf("task survived its client key: ok=%v err=%v", ok, err)
	}
}

func TestSaveKeepsOnlyTheNewestTasksPerClient(t *testing.T) {
	store, conn := testStore(t)
	ctx := context.Background()
	base := time.Unix(1_700_000_000, 0).UTC()

	for i := 0; i < videotask.MaxTasksPerClient+5; i++ {
		if err := store.Save(ctx, videotask.Task{
			ID: fmt.Sprintf("task-%04d", i), ClientKeyID: 7, ProviderID: 2, ProviderKeyID: 3,
			UpstreamTaskID: fmt.Sprintf("up-%04d", i), CreatedAt: base.Add(time.Duration(i) * time.Second),
		}); err != nil {
			t.Fatalf("Save(%d): %v", i, err)
		}
	}

	var rows int
	if err := conn.QueryRow(`SELECT COUNT(*) FROM video_tasks WHERE client_key_id = 7`).Scan(&rows); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	if rows != videotask.MaxTasksPerClient {
		t.Errorf("tasks = %d, want %d", rows, videotask.MaxTasksPerClient)
	}
	if _, ok, _ := store.Get(ctx, "task-0000"); ok {
		t.Error("oldest task survived the per-client limit")
	}
	if _, ok, _ := store.Get(ctx, fmt.Sprintf("task-%04d", videotask.MaxTasksPerClient+4)); !ok {
		t.Error("newest task was evicted")
	}
}

func TestExtractIDFromKnownShapes(t *testing.T) {
	tests := map[string]string{
		`{"id":"up-1"}`:               "up-1",
		`{"task_id":"up-2"}`:          "up-2",
		`{"taskId":"up-3"}`:           "up-3",
		`{"request_id":"up-4"}`:       "up-4",
		`{"data":{"id":"up-5"}}`:      "up-5",
		`{"data":{"task_id":"up-6"}}`: "up-6",
		`{"id":123}`:                  "",
		`{"status":"queued"}`:         "",
		`not json`:                    "",
	}
	for body, want := range tests {
		if got := videotask.ExtractID([]byte(body)); got != want {
			t.Errorf("ExtractID(%s) = %q, want %q", body, got, want)
		}
	}
}

func TestSaveAndGetRoundTrip(t *testing.T) {
	store, _ := testStore(t)
	ctx := context.Background()

	task := videotask.Task{
		ID: "pub-1", ClientKeyID: 7, ProviderID: 2, ProviderKeyID: 3,
		UpstreamTaskID: "up-9", CreatedAt: time.Unix(1_700_000_000, 0).UTC(),
	}
	if err := store.Save(ctx, task); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := store.Get(ctx, "pub-1")
	if err != nil || !ok {
		t.Fatalf("Get = %v, %v", ok, err)
	}
	if got != task {
		t.Errorf("task = %+v, want %+v", got, task)
	}

	if err := store.Save(ctx, task); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	if _, ok, _ := store.Get(ctx, "missing"); ok {
		t.Error("missing task found")
	}
}
