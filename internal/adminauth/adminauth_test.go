package adminauth_test

import (
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
)

func newAuth(t *testing.T, now func() time.Time) *adminauth.Auth {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	return adminauth.New(hash, []byte("test-signing-key"), time.Hour, now)
}

func TestLoginAndVerify(t *testing.T) {
	auth := newAuth(t, nil)

	if _, ok := auth.Login("wrong"); ok {
		t.Fatal("wrong password accepted")
	}
	token, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("right password rejected")
	}
	if !auth.Verify(token) {
		t.Fatal("issued token did not verify")
	}
	if auth.Verify(token + "x") {
		t.Fatal("tampered token verified")
	}
	if auth.Verify("not-a-token") {
		t.Fatal("garbage token verified")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	auth := newAuth(t, clock)

	token, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("login failed")
	}
	now = now.Add(2 * time.Hour)
	if auth.Verify(token) {
		t.Fatal("expired token verified")
	}
}

func TestInvalidateSessionsRejectsExistingTokens(t *testing.T) {
	auth := newAuth(t, nil)
	oldToken, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("login failed")
	}
	if !auth.Verify(oldToken) {
		t.Fatal("issued token did not verify")
	}

	auth.InvalidateSessions()
	if auth.Verify(oldToken) {
		t.Fatal("old token verified after session invalidation")
	}

	newToken, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("login after invalidation failed")
	}
	if !auth.Verify(newToken) {
		t.Fatal("new token did not verify after session invalidation")
	}
}

func TestSessionVersionSurvivesReload(t *testing.T) {
	auth := newAuth(t, nil)
	auth.SetSessionVersion(3)
	token, ok := auth.Login("hunter2")
	if !ok {
		t.Fatal("login failed")
	}

	reloaded := newAuth(t, nil)
	reloaded.SetSessionVersion(3)
	if !reloaded.Verify(token) {
		t.Fatal("token with the persisted session version did not verify")
	}
	reloaded.SetSessionVersion(4)
	if reloaded.Verify(token) {
		t.Fatal("token survived a newer session version")
	}
}

func TestBruteForceWindow(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	auth := newAuth(t, clock)

	for i := 0; i < 5; i++ {
		if !auth.Allow("1.2.3.4") {
			t.Fatalf("attempt %d blocked early", i)
		}
		auth.RecordFailure("1.2.3.4")
	}
	if auth.Allow("1.2.3.4") {
		t.Fatal("sixth attempt allowed")
	}
	if !auth.Allow("5.6.7.8") {
		t.Fatal("another IP was blocked")
	}

	now = now.Add(6 * time.Minute)
	if !auth.Allow("1.2.3.4") {
		t.Fatal("IP still blocked after the window")
	}
}

func TestSuccessClearsFailures(t *testing.T) {
	auth := newAuth(t, nil)
	for i := 0; i < 4; i++ {
		auth.RecordFailure("ip")
	}
	auth.RecordSuccess("ip")
	for i := 0; i < 4; i++ {
		if !auth.Allow("ip") {
			t.Fatalf("attempt %d blocked after a successful login", i)
		}
		auth.RecordFailure("ip")
	}
}

func TestSetPasswordHashReplacesThePassword(t *testing.T) {
	oldHash, _ := bcrypt.GenerateFromPassword([]byte("old-password"), bcrypt.MinCost)
	newHash, _ := bcrypt.GenerateFromPassword([]byte("new-password"), bcrypt.MinCost)
	auth := adminauth.New(oldHash, []byte("key"), time.Hour, nil)

	if _, ok := auth.Login("new-password"); ok {
		t.Fatal("new password worked before the change")
	}
	auth.SetPasswordHash(newHash)
	if _, ok := auth.Login("old-password"); ok {
		t.Fatal("old password still works after the change")
	}
	if _, ok := auth.Login("new-password"); !ok {
		t.Fatal("new password does not work after the change")
	}
}
