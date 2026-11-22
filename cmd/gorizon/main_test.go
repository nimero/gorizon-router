package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorizon-router/internal/db"
	"gorizon-router/internal/secretbox"
	"gorizon-router/internal/store"
)

func TestBootstrapAdminInitializesOnlyOnce(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "main.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	t.Setenv("GORIZON_ADMIN_PASSWORD", "first-password")
	if err := bootstrapAdmin(ctx, conn); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	auth, err := store.LoadAdminAuth(ctx, conn)
	if err != nil || auth == nil {
		t.Fatalf("admin auth = %v, %v", auth, err)
	}
	if _, ok := auth.Login("first-password"); !ok {
		t.Fatal("initialized password does not work")
	}

	t.Setenv("GORIZON_ADMIN_PASSWORD", "second-password")
	if err := bootstrapAdmin(ctx, conn); err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	auth2, err := store.LoadAdminAuth(ctx, conn)
	if err != nil || auth2 == nil {
		t.Fatalf("reloaded admin auth = %v, %v", auth2, err)
	}
	if _, ok := auth2.Login("first-password"); !ok {
		t.Fatal("bootstrap overwrote the existing password")
	}
	if _, ok := auth2.Login("second-password"); ok {
		t.Fatal("bootstrap accepted the environment password over the stored one")
	}
}

func TestBootstrapAdminEncryptsJWTSecret(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "secret.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	box, err := secretbox.New(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	store.SetSecretBox(box)
	t.Cleanup(func() { store.SetSecretBox(nil) })
	t.Setenv("GORIZON_ADMIN_PASSWORD", "first-password")
	if err := bootstrapAdmin(ctx, conn); err != nil {
		t.Fatalf("bootstrap: %v", err)
	}

	var stored string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'admin_jwt_secret'`).Scan(&stored); err != nil {
		t.Fatalf("read secret: %v", err)
	}
	if !secretbox.IsSealed(stored) {
		t.Fatalf("admin_jwt_secret = %q, want ciphertext", stored)
	}

	if err := store.SetSetting(ctx, conn, "admin_jwt_secret", "legacy-plain-signing-key"); err != nil {
		t.Fatalf("write legacy secret: %v", err)
	}
	if err := bootstrapAdmin(ctx, conn); err != nil {
		t.Fatalf("second bootstrap: %v", err)
	}
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'admin_jwt_secret'`).Scan(&stored); err != nil {
		t.Fatalf("read secret: %v", err)
	}
	if !secretbox.IsSealed(stored) || strings.Contains(stored, "legacy-plain-signing-key") {
		t.Fatalf("legacy secret = %q, want ciphertext", stored)
	}
	plain, err := store.OpenAdminJWTSecret(stored)
	if err != nil || plain != "legacy-plain-signing-key" {
		t.Fatalf("opened secret = %q, %v", plain, err)
	}
}

func TestSettingDurationAndEnv(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "duration.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if got := settingDuration(ctx, conn, "cache_ttl_seconds", time.Hour); got != time.Hour {
		t.Errorf("missing duration = %v", got)
	}
	if err := store.SetSetting(ctx, conn, "cache_ttl_seconds", "120"); err != nil {
		t.Fatalf("set duration: %v", err)
	}
	if got := settingDuration(ctx, conn, "cache_ttl_seconds", time.Hour); got != 2*time.Minute {
		t.Errorf("duration = %v, want 2m", got)
	}
	if got := env("GORIZON_TEST_UNSET", "fallback"); got != "fallback" {
		t.Errorf("env fallback = %q", got)
	}
}

func TestValidatePprofAddr(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:6061", "[::1]:6061", "localhost:6061"} {
		if err := validatePprofAddr(addr); err != nil {
			t.Errorf("validatePprofAddr(%q) = %v, want nil", addr, err)
		}
	}
	for _, addr := range []string{"0.0.0.0:6061", ":6061", "10.0.0.5:6061", "example.com:6061", "6061"} {
		if err := validatePprofAddr(addr); err == nil {
			t.Errorf("validatePprofAddr(%q) was accepted, want a loopback-only error", addr)
		}
	}
}

func TestEnvBool(t *testing.T) {
	t.Setenv("GORIZON_TEST_BOOL", "true")
	if !envBool("GORIZON_TEST_BOOL", false) {
		t.Error("true was not parsed")
	}
	t.Setenv("GORIZON_TEST_BOOL", "0")
	if envBool("GORIZON_TEST_BOOL", true) {
		t.Error("0 was not parsed as false")
	}
	t.Setenv("GORIZON_TEST_BOOL", "")
	if !envBool("GORIZON_TEST_BOOL", true) {
		t.Error("empty value did not use the fallback")
	}
}

func TestSettingInt64(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "int64.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if got := settingInt64(ctx, conn, "cache_max_bytes", 512); got != 512 {
		t.Errorf("missing int = %d, want fallback", got)
	}
	if err := store.SetSetting(ctx, conn, "cache_max_bytes", "2048"); err != nil {
		t.Fatalf("set int: %v", err)
	}
	if got := settingInt64(ctx, conn, "cache_max_bytes", 512); got != 2048 {
		t.Errorf("int = %d, want 2048", got)
	}
	if err := store.SetSetting(ctx, conn, "cache_max_bytes", "-1"); err != nil {
		t.Fatalf("set negative int: %v", err)
	}
	if got := settingInt64(ctx, conn, "cache_max_bytes", 512); got != 512 {
		t.Errorf("negative int = %d, want the fallback", got)
	}
}
