package store_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/store"
)

func TestLoadAdminAuth(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_password_hash', ?)`, string(hash))
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_jwt_secret', 'secret')`)
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_session_epoch', '2')`)

	auth, err := store.LoadAdminAuth(ctx, conn)
	if err != nil || auth == nil {
		t.Fatalf("LoadAdminAuth = %v, %v", auth, err)
	}
	if version := auth.SessionVersion(); version != 2 {
		t.Errorf("session version = %d, want the persisted 2", version)
	}
	if _, ok := auth.Login("hunter2"); !ok {
		t.Error("password from settings rejected")
	}
	if _, ok := auth.Login("wrong"); ok {
		t.Error("wrong password accepted")
	}
}

func TestLoadAdminAuthDisabledWithoutSettings(t *testing.T) {
	conn := migrate(t)

	auth, err := store.LoadAdminAuth(context.Background(), conn)
	if err != nil || auth != nil {
		t.Fatalf("LoadAdminAuth = %v, %v, want nil and no error", auth, err)
	}
}

// The reset-admin-password command writes in another process. A running server
// must notice the new epoch, swap the hash and drop the old sessions.
func TestWatchAdminCredentialsPicksUpAnExternalReset(t *testing.T) {
	conn := migrate(t)
	ctx := context.Background()

	oldHash, err := bcrypt.GenerateFromPassword([]byte("old-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte("new-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	if err := store.SetAdminPasswordAndEpoch(ctx, conn, string(oldHash), "3"); err != nil {
		t.Fatalf("SetAdminPasswordAndEpoch: %v", err)
	}
	exec(t, conn, `INSERT INTO settings (key, value) VALUES ('admin_jwt_secret', 'secret')`)
	auth, err := store.LoadAdminAuth(ctx, conn)
	if err != nil || auth == nil {
		t.Fatalf("LoadAdminAuth = %v, %v", auth, err)
	}

	watchCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)
	go store.WatchAdminCredentials(watchCtx, conn, auth, 10*time.Millisecond)

	if err := store.SetAdminPasswordAndEpoch(ctx, conn, string(newHash), "4"); err != nil {
		t.Fatalf("SetAdminPasswordAndEpoch: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for auth.SessionVersion() != 4 {
		if time.Now().After(deadline) {
			t.Fatalf("session version = %d, want the reloaded 4", auth.SessionVersion())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !auth.CheckPassword("new-password") {
		t.Error("the reloaded hash does not accept the new password")
	}
	if auth.CheckPassword("old-password") {
		t.Error("the old password still verifies after the reset")
	}
}
