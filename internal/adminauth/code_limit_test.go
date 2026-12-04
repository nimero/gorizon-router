package adminauth_test

import (
	"testing"
	"time"

	"gorizon-router/internal/adminauth"
)

func TestSecondFactorFailuresLockAcrossAddresses(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	auth := adminauth.New(nil, []byte("key"), time.Hour, func() time.Time { return now })
	for range 10 {
		if !auth.CodeAllowed() {
			t.Fatal("locked before the limit")
		}
		auth.RecordCodeFailure()
	}
	if auth.CodeAllowed() {
		t.Fatal("still allowed after ten wrong codes")
	}
	now = now.Add(15 * time.Minute)
	if !auth.CodeAllowed() {
		t.Error("the lock did not expire")
	}
}
