package videotask_test

import (
	"context"
	"database/sql"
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
	return videotask.NewStore(conn), conn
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
