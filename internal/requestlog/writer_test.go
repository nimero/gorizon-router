package requestlog_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/requestlog"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "logs.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.Migrate(context.Background(), conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return conn
}

func event(n int) requestlog.Event {
	return requestlog.Event{
		CreatedAt:      time.Unix(int64(1_700_000_000+n), 0).UTC(),
		ClientKeyID:    int64(n),
		ClientKeyName:  "app",
		ModelRequested: "m",
		ModelUsed:      "m",
		Modality:       "chat",
		StatusCode:     200,
		DurationMs:     12,
		Cost:           0.5,
	}
}

func TestWriterCountsEventsThatCannotBeWritten(t *testing.T) {
	conn := testDB(t)
	if _, err := conn.Exec(`DROP TABLE request_logs`); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	w := requestlog.NewWriter(conn, 16, 4, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	for i := 0; i < 4; i++ {
		w.Enqueue(event(i))
	}

	deadline := time.Now().Add(10 * time.Second)
	for w.Dropped() < 4 {
		if time.Now().After(deadline) {
			t.Fatalf("dropped = %d, want 4", w.Dropped())
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
}

func TestWriterDoesNotPauseOnPermanentErrors(t *testing.T) {
	conn := testDB(t)
	if _, err := conn.Exec(`DROP TABLE request_logs`); err != nil {
		t.Fatalf("drop table: %v", err)
	}
	writer := requestlog.NewWriter(conn, 16, 1, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		writer.Run(ctx)
		close(done)
	}()
	started := time.Now()
	if !writer.Enqueue(event(1)) {
		t.Fatal("enqueue dropped")
	}
	deadline := time.Now().Add(5 * time.Second)
	for writer.Dropped() < 1 {
		if time.Now().After(deadline) {
			t.Fatalf("dropped = %d, want 1", writer.Dropped())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if elapsed := time.Since(started); elapsed > 250*time.Millisecond {
		t.Errorf("permanent error took %v, want no retry pauses", elapsed)
	}
	cancel()
	<-done
}

func waitForRows(t *testing.T, conn *sql.DB, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		var n int
		if err := conn.QueryRow(`SELECT COUNT(*) FROM request_logs`).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		if n >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("rows = %d, want %d", n, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestWriterFlushesBatches(t *testing.T) {
	conn := testDB(t)
	writer := requestlog.NewWriter(conn, 16, 3, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		writer.Run(ctx)
		close(done)
	}()

	for i := 0; i < 5; i++ {
		if !writer.Enqueue(event(i)) {
			t.Fatalf("enqueue %d dropped", i)
		}
	}
	waitForRows(t, conn, 5, 5*time.Second)

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not stop")
	}
	if writer.Dropped() != 0 {
		t.Errorf("dropped = %d, want 0", writer.Dropped())
	}
}

// Shutdown must flush what is still buffered, including with a large batch
// size that would otherwise never trigger.
func TestWriterDrainsOnShutdown(t *testing.T) {
	conn := testDB(t)
	writer := requestlog.NewWriter(conn, 16, 1000, time.Hour)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		writer.Run(ctx)
		close(done)
	}()

	for i := 0; i < 3; i++ {
		writer.Enqueue(event(i))
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("writer did not stop")
	}
	waitForRows(t, conn, 3, time.Second)
}

func TestFullQueueDropsInsteadOfBlocking(t *testing.T) {
	conn := testDB(t)
	writer := requestlog.NewWriter(conn, 1, 10, time.Hour)

	if !writer.Enqueue(event(1)) {
		t.Fatal("first enqueue dropped")
	}
	if writer.Enqueue(event(2)) {
		t.Fatal("second enqueue accepted into a full queue")
	}
	if writer.Dropped() != 1 {
		t.Errorf("dropped = %d, want 1", writer.Dropped())
	}
}

func TestConcurrentEnqueueAndRunAreRaceFree(t *testing.T) {
	conn := testDB(t)
	writer := requestlog.NewWriter(conn, 1024, 16, 5*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		writer.Run(ctx)
		close(done)
	}()

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				writer.Enqueue(event(base + i))
			}
		}(w * 100)
	}
	wg.Wait()
	waitForRows(t, conn, 200, 5*time.Second)
	cancel()
	<-done
}
