package adminauth_test

import (
	"fmt"
	"sync"
	"sync/atomic"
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

func TestSetupTokenLifecycle(t *testing.T) {
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	auth := adminauth.New(nil, []byte("test-signing-key"), time.Hour, clock)
	if !auth.SetupRequired() {
		t.Fatal("an empty hash did not require setup")
	}
	token, fresh := auth.SetupToken()
	if token == "" || !fresh {
		t.Fatalf("SetupToken = %q, %v", token, fresh)
	}
	if again, fresh := auth.SetupToken(); again != token || fresh {
		t.Errorf("second SetupToken = %q, %v; want the same token", again, fresh)
	}
	if auth.ConsumeSetupToken("wrong") {
		t.Error("wrong setup token consumed")
	}
	if !auth.ConsumeSetupToken(token) {
		t.Error("valid setup token rejected")
	}
	if auth.ConsumeSetupToken(token) {
		t.Error("setup token was reusable")
	}

	token, fresh = auth.SetupToken()
	if token == "" || !fresh {
		t.Fatalf("token after use = %q, %v", token, fresh)
	}
	now = now.Add(31 * time.Minute)
	if auth.ConsumeSetupToken(token) {
		t.Error("expired setup token accepted")
	}
	next, fresh := auth.SetupToken()
	if next == token || !fresh {
		t.Errorf("expired token was not replaced: %q %v", next, fresh)
	}
}

func TestConfiguredPasswordEndsSetup(t *testing.T) {
	auth := adminauth.New(nil, []byte("test-signing-key"), time.Hour, nil)
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	auth.SetPasswordHash(hash)
	if auth.SetupRequired() {
		t.Fatal("setup still required after storing a hash")
	}
	if _, ok := auth.Login("hunter2"); !ok {
		t.Fatal("login failed after configuring the password")
	}
}

func TestEmptyHashNeverAuthenticates(t *testing.T) {
	auth := adminauth.New(nil, []byte("test-signing-key"), time.Hour, nil)
	if _, ok := auth.Login(""); ok {
		t.Fatal("empty password logged in without a hash")
	}
	if auth.CheckPassword("") {
		t.Fatal("empty hash accepted a password")
	}
}

func TestBruteForceWindow(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	auth := newAuth(t, clock)

	for i := 0; i < 5; i++ {
		if !auth.Reserve("1.2.3.4") {
			t.Fatalf("attempt %d blocked early", i)
		}
	}
	if auth.Reserve("1.2.3.4") {
		t.Fatal("sixth attempt allowed")
	}
	if !auth.Reserve("5.6.7.8") {
		t.Fatal("another IP was blocked")
	}

	now = now.Add(6 * time.Minute)
	if !auth.Reserve("1.2.3.4") {
		t.Fatal("IP still blocked after the window")
	}
}

func TestSuccessClearsFailures(t *testing.T) {
	auth := newAuth(t, nil)
	for i := 0; i < 4; i++ {
		if !auth.Reserve("ip") {
			t.Fatalf("attempt %d blocked before the success", i)
		}
	}
	auth.RecordSuccess("ip")
	for i := 0; i < 4; i++ {
		if !auth.Reserve("ip") {
			t.Fatalf("attempt %d blocked after a successful login", i)
		}
	}
}

func TestReserveIsAtomicUnderConcurrency(t *testing.T) {
	auth := newAuth(t, nil)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if auth.Reserve("1.2.3.4") {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := allowed.Load(); got != 5 {
		t.Errorf("reserved attempts = %d, want 5", got)
	}
}

func TestGlobalLoginLimit(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	auth := newAuth(t, clock)

	for i := 0; i < 30; i++ {
		if !auth.Reserve(fmt.Sprintf("10.0.0.%d", i+1)) {
			t.Fatalf("attempt %d blocked early", i)
		}
	}
	if auth.Reserve("10.0.1.1") {
		t.Fatal("the 31st attempt crossed the global limit")
	}
	now = now.Add(61 * time.Second)
	if !auth.Reserve("10.0.1.1") {
		t.Fatal("a new attempt after the global window was blocked")
	}
}

func TestSuccessReleasesTheGlobalSlot(t *testing.T) {
	auth := newAuth(t, nil)
	for i := 0; i < 30; i++ {
		if !auth.Reserve(fmt.Sprintf("10.0.0.%d", i+1)) {
			t.Fatalf("attempt %d blocked early", i)
		}
	}
	auth.RecordSuccess("10.0.0.30")
	if !auth.Reserve("10.0.1.1") {
		t.Fatal("a successful login did not release its global slot")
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
