package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/db"
	"gorizon-router/internal/secretbox"
	"gorizon-router/internal/store"
)

func TestVersionJSON(t *testing.T) {
	var out bytes.Buffer
	if code := commandVersion([]string{"-json"}, &out); code != 0 {
		t.Fatalf("version exit = %d", code)
	}
	var payload struct {
		Version string `json:"version"`
		Go      string `json:"go"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode version: %v\n%s", err, out.String())
	}
	if payload.Version == "" || payload.Go == "" {
		t.Errorf("version payload = %+v", payload)
	}
}

func TestBackupCopiesDatabaseAndRefusesOverwrite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GORIZON_DATA_DIR", dir)
	conn, err := db.Open(filepath.Join(dir, "gorizon.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(context.Background(), conn); err != nil {
		conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO settings (key, value) VALUES ('backup_marker', 'v1')`); err != nil {
		conn.Close()
		t.Fatalf("seed: %v", err)
	}
	conn.Close()

	destination := filepath.Join(t.TempDir(), "backup.db")
	var out, errOut bytes.Buffer
	if code := commandBackup([]string{destination}, &out, &errOut); code != 0 {
		t.Fatalf("backup exit = %d: %s", code, errOut.String())
	}
	backup, err := db.Open(destination)
	if err != nil {
		t.Fatalf("open backup: %v", err)
	}
	var marker string
	if err := backup.QueryRow(`SELECT value FROM settings WHERE key = 'backup_marker'`).Scan(&marker); err != nil {
		backup.Close()
		t.Fatalf("read backup: %v", err)
	}
	backup.Close()
	if marker != "v1" {
		t.Errorf("backup marker = %q", marker)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(destination)
		if err != nil {
			t.Fatalf("stat backup: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Errorf("backup permissions = %04o, want 0600", info.Mode().Perm())
		}
	}
	if code := commandBackup([]string{destination}, &out, &errOut); code != 1 {
		t.Errorf("overwrite backup exit = %d, want 1", code)
	}
}

func TestResetAdminPasswordRotatesTheEpoch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GORIZON_DATA_DIR", dir)
	masterKey := strings.Repeat("ab", 32)
	t.Setenv("GORIZON_MASTER_KEY", masterKey)
	box, err := secretbox.New(masterKey)
	if err != nil {
		t.Fatalf("secretbox: %v", err)
	}
	conn, err := db.OpenWrite(filepath.Join(dir, "gorizon.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(context.Background(), conn); err != nil {
		conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	if err := store.EnsureMasterKeyCanary(context.Background(), conn, box); err != nil {
		conn.Close()
		t.Fatalf("canary: %v", err)
	}
	if _, err := conn.Exec(`INSERT INTO settings (key, value) VALUES ('admin_session_epoch', '7')`); err != nil {
		conn.Close()
		t.Fatalf("seed epoch: %v", err)
	}
	conn.Close()

	var out, errOut bytes.Buffer
	code := commandResetPassword(nil, strings.NewReader("another-strong-pass\n"), &out, &errOut)
	if code != 0 {
		t.Fatalf("reset exit = %d: %s", code, errOut.String())
	}
	conn, err = db.Open(filepath.Join(dir, "gorizon.db"))
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer conn.Close()
	var hash, epoch string
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'admin_password_hash'`).Scan(&hash); err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if err := conn.QueryRow(`SELECT value FROM settings WHERE key = 'admin_session_epoch'`).Scan(&epoch); err != nil {
		t.Fatalf("read epoch: %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("another-strong-pass")) != nil {
		t.Error("new password does not verify")
	}
	if epoch != "8" {
		t.Errorf("epoch = %s, want 8", epoch)
	}
}

func TestDoctorReportsMissingAdminAndValidSchema(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GORIZON_DATA_DIR", dir)
	t.Setenv("GORIZON_MASTER_KEY", strings.Repeat("ab", 32))
	t.Setenv("GORIZON_PORT", "0")
	conn, err := db.Open(filepath.Join(dir, "gorizon.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.Migrate(context.Background(), conn); err != nil {
		conn.Close()
		t.Fatalf("migrate: %v", err)
	}
	conn.Close()

	var out, errOut bytes.Buffer
	if code := commandDoctor([]string{"-json"}, &out, &errOut); code != 1 {
		t.Fatalf("doctor exit = %d, want 1 for a missing admin password: %s", code, errOut.String())
	}
	var payload struct {
		OK     bool `json:"ok"`
		Checks []struct {
			Check  string `json:"check"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("decode doctor: %v\n%s", err, out.String())
	}
	foundSchema, foundAdmin := false, false
	for _, check := range payload.Checks {
		if check.Check == "schema" && check.Status == "OK" {
			foundSchema = true
		}
		if check.Check == "admin password" && check.Status == "ERROR" {
			foundAdmin = true
		}
	}
	if !foundSchema {
		t.Errorf("doctor did not confirm the schema: %s", out.String())
	}
	if !foundAdmin {
		t.Errorf("doctor did not report the missing admin password: %s", out.String())
	}
}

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

func TestListenAddressFollowsTheEnvironment(t *testing.T) {
	t.Setenv("GORIZON_LISTEN_ADDR", "")
	t.Setenv("GORIZON_PORT", "")
	if got := listenAddress(); got != "0.0.0.0:8080" {
		t.Errorf("default listen address = %q, want 0.0.0.0:8080", got)
	}

	t.Setenv("GORIZON_LISTEN_ADDR", "127.0.0.1")
	t.Setenv("GORIZON_PORT", "9090")
	if got := listenAddress(); got != "127.0.0.1:9090" {
		t.Errorf("listen address = %q, want 127.0.0.1:9090", got)
	}

	t.Setenv("GORIZON_LISTEN_ADDR", "::1")
	if got := listenAddress(); got != "[::1]:9090" {
		t.Errorf("IPv6 listen address = %q, want [::1]:9090", got)
	}
}
