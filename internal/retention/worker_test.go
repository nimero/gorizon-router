package retention_test

import (
	"context"
	"testing"
	"time"

	"gorizon-router/internal/retention"
)

// The worker must clean immediately on start, keep ticking, and stop
// promptly when its context is cancelled.
func TestWorkerCleansOnStartAndStopsOnCancel(t *testing.T) {
	conn := migrate(t)
	insertCache(t, conn, "expired", time.Now().Add(-time.Minute))

	worker := retention.NewWorker(conn, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		worker.Run(ctx)
		close(done)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for count(t, conn, "response_cache") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("worker did not purge the expired cache row")
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after cancel")
	}
}
