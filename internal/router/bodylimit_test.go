package router

import (
	"context"
	"testing"
	"time"
)

func TestBodyLimiterFailsFastWhenTheBudgetIsTaken(t *testing.T) {
	limiter := newBodyLimiter(2 * bodySlotBytes)
	if !limiter.acquire(context.Background(), 2*bodySlotBytes) {
		t.Fatal("could not reserve an empty budget")
	}
	defer limiter.release(2 * bodySlotBytes)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	started := time.Now()
	if limiter.acquire(ctx, bodySlotBytes) {
		t.Fatal("acquired slots from a full budget")
	}
	if elapsed := time.Since(started); elapsed > 250*time.Millisecond {
		t.Fatalf("a full budget blocked for %v, want an immediate refusal", elapsed)
	}
}

func TestBodyLimiterRollsBackAPartialAcquisition(t *testing.T) {
	limiter := newBodyLimiter(3 * bodySlotBytes)
	if !limiter.acquire(context.Background(), 2*bodySlotBytes) {
		t.Fatal("could not reserve two slots")
	}
	defer limiter.release(2 * bodySlotBytes)

	if limiter.acquire(context.Background(), 2*bodySlotBytes) {
		t.Fatal("acquired two slots when only one was free")
	}
	if got := len(limiter.slots); got != 2 {
		t.Fatalf("slots held = %d, want the partial acquisition rolled back to 2", got)
	}
}
