package adminauth_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/adminauth"
)

func TestSecondFactorFailuresLockAcrossAddresses(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	auth := adminauth.New(nil, []byte("key"), time.Hour, func() time.Time { return now })
	var (
		wg      sync.WaitGroup
		allowed atomic.Int64
	)
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if auth.ReserveCode() {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("a parallel burst got %d guesses, want 10", allowed.Load())
	}
	auth.ReleaseCode()
	if !auth.ReserveCode() || auth.ReserveCode() {
		t.Error("a correct code did not return exactly one booking")
	}
	now = now.Add(15 * time.Minute)
	if !auth.ReserveCode() {
		t.Error("the lock did not expire")
	}
}
