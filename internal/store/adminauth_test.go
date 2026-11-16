package store_test

import (
	"context"
	"testing"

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
