package router

import (
	"context"
	"io"
	"os"
	"testing"
	"time"
)

func TestBodyLimiterFailsFastWhenTheBudgetIsTaken(t *testing.T) {
	limiter := newBodyLimiter(2 * bodySlotBytes)
	if !limiter.acquire(context.Background(), 2) {
		t.Fatal("could not reserve an empty budget")
	}
	defer limiter.release(2)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := time.Now()
	if limiter.acquire(ctx, 1) {
		t.Fatal("acquired slots from a full budget")
	}
	if elapsed := time.Since(started); elapsed > 250*time.Millisecond {
		t.Fatalf("a full budget blocked for %v, want an immediate refusal", elapsed)
	}
}

func TestBodyLimiterRollsBackAPartialAcquisition(t *testing.T) {
	limiter := newBodyLimiter(3 * bodySlotBytes)
	if !limiter.acquire(context.Background(), 2) {
		t.Fatal("could not reserve two slots")
	}
	defer limiter.release(2)

	if limiter.acquire(context.Background(), 2) {
		t.Fatal("acquired two slots when only one was free")
	}
	if got := len(limiter.slots); got != 2 {
		t.Fatalf("slots held = %d, want the partial acquisition rolled back to 2", got)
	}
}

func TestSlotCountRoundsUpToWholeSlots(t *testing.T) {
	limiter := newBodyLimiter(4 * bodySlotBytes)
	for _, c := range []struct {
		bytes int64
		want  int
	}{
		{0, 0},
		{-1, 0},
		{1, 1},
		{bodySlotBytes, 1},
		{bodySlotBytes + 1, 2},
		{3 * bodySlotBytes, 3},
	} {
		if got := limiter.slotCount(c.bytes); got != c.want {
			t.Errorf("slotCount(%d) = %d, want %d", c.bytes, got, c.want)
		}
	}
}

func TestMultipartSectionsHaveIndependentOffsets(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "upload-*")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	t.Cleanup(func() { file.Close() })
	if _, err := file.WriteString("abcdef"); err != nil {
		t.Fatalf("write: %v", err)
	}
	body := &multipartBody{file: file, size: 6}
	first := body.section()
	second := body.section()

	buf := make([]byte, 3)
	if _, err := io.ReadFull(first, buf); err != nil || string(buf) != "abc" {
		t.Fatalf("first read = %q, %v", buf, err)
	}
	// A transport still draining the previous attempt moves the shared file;
	// the next attempt must keep its own offset.
	if _, err := file.Seek(5, io.SeekStart); err != nil {
		t.Fatalf("seek: %v", err)
	}
	if _, err := io.ReadFull(second, buf); err != nil || string(buf) != "abc" {
		t.Fatalf("second read = %q, %v", buf, err)
	}
}
