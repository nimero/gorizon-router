package requestlog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"gorizon-router/internal/db"
)

// busyError returns a real SQLITE_BUSY: a second connection holds the write
// lock and the reader refuses to wait for it.
func busyError(t *testing.T, path string) error {
	t.Helper()
	locker, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("open locker: %v", err)
	}
	t.Cleanup(func() { locker.Close() })
	tx, err := locker.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(`INSERT INTO request_logs (request_id, created_at, model_requested, model_used, modality, status_code)
		VALUES ('lock', 1, 'm', 'm', 'chat', 200)`); err != nil {
		t.Fatalf("take the write lock: %v", err)
	}
	reader, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	defer reader.Close()
	_, busy := reader.Exec(`INSERT INTO request_logs (request_id, created_at, model_requested, model_used, modality, status_code)
		VALUES ('probe', 2, 'm', 'm', 'chat', 200)`)
	if err := tx.Rollback(); err != nil {
		t.Fatalf("release: %v", err)
	}
	if busy == nil {
		t.Fatal("the locked database accepted a write")
	}
	return busy
}

func batchOf(n int) []Event {
	batch := make([]Event, n)
	for i := range batch {
		batch[i] = Event{CreatedAt: time.Unix(int64(1000+i), 0).UTC(), ModelRequested: "m", ModelUsed: "m", Modality: "chat", StatusCode: 200}
	}
	return batch
}

// A transient failure keeps the batch whole: splitting it would multiply the
// attempts and still lose events.
func TestBusyKeepsTheBatchWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "busy.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	busy := busyError(t, path)
	if !transientError(busy) {
		t.Fatalf("error %v is not classified as transient", busy)
	}

	writer := NewWriter(conn, 16, 4, time.Millisecond)
	var sizes []int
	writer.insertFn = func(_ context.Context, batch []Event) error {
		sizes = append(sizes, len(batch))
		if len(sizes) < 3 {
			return busy
		}
		return nil
	}

	writer.insertWithRetry(context.Background(), batchOf(4))
	if writer.Dropped() != 0 {
		t.Fatalf("dropped = %d, want the batch retried and written", writer.Dropped())
	}
	if len(sizes) != 3 {
		t.Fatalf("attempts = %v, want three", sizes)
	}
	for _, size := range sizes {
		if size != 4 {
			t.Fatalf("attempt sizes = %v, want the whole batch every time", sizes)
		}
	}
}

// A permanent failure is the only case that splits: one bad row must not take
// its neighbours with it.
func TestPermanentFailureSplitsTheBatch(t *testing.T) {
	writer := NewWriter(nil, 16, 4, time.Millisecond)
	var sizes []int
	writer.insertFn = func(_ context.Context, batch []Event) error {
		sizes = append(sizes, len(batch))
		if len(batch) == 1 {
			return nil
		}
		return errors.New("no such column")
	}

	writer.insertWithRetry(context.Background(), batchOf(4))
	want := []int{4, 2, 1, 1, 2, 1, 1}
	if fmt.Sprint(sizes) != fmt.Sprint(want) {
		t.Fatalf("attempt sizes = %v, want %v", sizes, want)
	}
	if writer.Dropped() != 0 {
		t.Errorf("dropped = %d, want every row written", writer.Dropped())
	}
}

// A batch the database never accepts is counted once, as a batch.
func TestBusyExhaustionDropsTheBatchOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "busy.db")
	conn, err := db.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	busy := busyError(t, path)

	writer := NewWriter(conn, 16, 4, time.Millisecond)
	attempts := 0
	writer.insertFn = func(_ context.Context, batch []Event) error {
		attempts++
		return busy
	}

	writer.insertWithRetry(context.Background(), batchOf(4))
	if attempts != batchWriteAttempts {
		t.Errorf("attempts = %d, want %d", attempts, batchWriteAttempts)
	}
	if writer.Dropped() != 4 {
		t.Errorf("dropped = %d, want the four events of the batch", writer.Dropped())
	}
}
