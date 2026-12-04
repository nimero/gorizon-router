package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/buildinfo"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/secretbox"
	"gorizon-router/internal/store"
)

func commandVersion(args []string, out io.Writer) int {
	flags := flag.NewFlagSet("version", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print json")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	info := struct {
		Version string `json:"version"`
		Commit  string `json:"commit"`
		Date    string `json:"date"`
		Go      string `json:"go"`
	}{buildinfo.Version, buildinfo.Commit, buildinfo.Date, runtime.Version()}
	if *asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(info)
		return 0
	}
	fmt.Fprintf(out, "gorizon %s\n", info.Version)
	fmt.Fprintf(out, "commit: %s\n", info.Commit)
	fmt.Fprintf(out, "date:   %s\n", info.Date)
	fmt.Fprintf(out, "go:     %s\n", info.Go)
	return 0
}

type doctorCheck struct {
	Check  string `json:"check"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func commandDoctor(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("doctor", flag.ContinueOnError)
	flags.SetOutput(errOut)
	asJSON := flags.Bool("json", false, "print json")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	checkCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	checks := runDoctor(checkCtx)
	failed := false
	for _, check := range checks {
		if check.Status == "ERROR" {
			failed = true
		}
	}
	if *asJSON {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(map[string]any{"ok": !failed, "checks": checks})
	} else {
		writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(writer, "CHECK\tSTATUS\tDETAIL")
		for _, check := range checks {
			fmt.Fprintf(writer, "%s\t%s\t%s\n", check.Check, check.Status, check.Detail)
		}
		writer.Flush()
	}
	if failed {
		return 1
	}
	return 0
}

func runDoctor(ctx context.Context) []doctorCheck {
	var checks []doctorCheck
	add := func(name, status, detail string) {
		checks = append(checks, doctorCheck{Check: name, Status: status, Detail: detail})
	}

	dataDir := env("GORIZON_DATA_DIR", "./data")
	absolute, err := filepath.Abs(dataDir)
	if err != nil {
		add("data directory", "ERROR", err.Error())
		return checks
	}
	if info, err := os.Stat(absolute); err != nil {
		add("data directory", "ERROR", err.Error())
	} else if err := checkPermissions(absolute, info.Mode().Perm(), 0o700); err != nil {
		add("data directory", "ERROR", err.Error())
	} else {
		add("data directory", "OK", absolute)
	}

	keyPresent := true
	box, keyErr := secretbox.New(os.Getenv("GORIZON_MASTER_KEY"))
	if keyErr != nil {
		keyPresent = false
		add("master key", "ERROR", keyErr.Error())
	} else {
		add("master key", "OK", "configured")
	}

	dbPath := filepath.Join(absolute, "gorizon.db")
	if _, err := os.Stat(dbPath); err != nil {
		add("database", "ERROR", "database file is missing: "+dbPath)
		return checks
	}
	conn, err := db.Open(dbPath)
	if err != nil {
		add("database", "ERROR", err.Error())
		return checks
	}
	defer conn.Close()
	add("database", "OK", dbPath)
	permissionsOK := true
	for _, suffix := range []string{"", "-wal", "-shm"} {
		info, err := os.Stat(dbPath + suffix)
		if err != nil {
			continue
		}
		if err := checkPermissions(dbPath+suffix, info.Mode().Perm(), 0o600); err != nil {
			add("database permissions", "ERROR", err.Error())
			permissionsOK = false
			break
		}
	}
	if permissionsOK {
		if runtime.GOOS == "windows" {
			add("database permissions", "OK", "not enforced on Windows")
		} else {
			add("database permissions", "OK", "0600")
		}
	}

	var integrity string
	if err := conn.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&integrity); err != nil {
		add("integrity", "ERROR", err.Error())
	} else if integrity != "ok" {
		add("integrity", "ERROR", integrity)
	} else {
		add("integrity", "OK", "ok")
	}

	var schema int
	if err := conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&schema); err != nil {
		add("schema", "ERROR", err.Error())
	} else if schema != db.LatestVersion() {
		add("schema", "ERROR", fmt.Sprintf("version %d, want %d", schema, db.LatestVersion()))
	} else {
		add("schema", "OK", fmt.Sprintf("version %d", schema))
	}

	if keyPresent {
		canary, err := store.GetSetting(ctx, conn, store.CanarySetting)
		switch {
		case err != nil:
			add("master key canary", "ERROR", err.Error())
		case canary == "":
			add("master key canary", "WARN", "not created yet")
		default:
			plain, err := box.Open(canary)
			if err != nil {
				add("master key canary", "ERROR", "the key does not open this database")
			} else if plain == "" {
				add("master key canary", "ERROR", "canary is empty")
			} else {
				add("master key canary", "OK", "matches")
			}
		}
	}

	hash, err := store.GetSetting(ctx, conn, "admin_password_hash")
	if err != nil {
		add("admin password", "ERROR", err.Error())
	} else if hash == "" {
		add("admin password", "ERROR", "not configured; open /admin/setup")
	} else {
		add("admin password", "OK", "configured")
	}

	port := env("GORIZON_PORT", "8080")
	if free, detail := checkPort(port); free {
		add("http port", "OK", detail)
	} else {
		add("http port", "ERROR", detail)
	}

	proxyConfigs, err := store.LoadProxyState(ctx, conn)
	if err != nil {
		add("proxies", "ERROR", err.Error())
		return checks
	}
	proxyState := proxy.NewState(proxyConfigs)
	if len(proxyConfigs) > 0 {
		proxy.NewHealthChecker(proxyState, proxy.DefaultHealthTimeout).Check(ctx)
	}
	alive, total := proxyState.Stats()
	status := "OK"
	if total > 0 && alive == 0 {
		status = "ERROR"
	}
	add("proxies", status, fmt.Sprintf("%d/%d alive", alive, total))

	hot, err := store.LoadHotConfig(ctx, conn)
	if err != nil {
		add("providers", "ERROR", err.Error())
		return checks
	}
	for _, provider := range hot.Providers {
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		detail, probeErr := probeProvider(probeCtx, provider, proxyState)
		cancel()
		name := "provider " + provider.Name
		if probeErr != nil {
			add(name, "ERROR", probeErr.Error())
		} else {
			add(name, "OK", detail)
		}
	}
	return checks
}

func checkPermissions(path string, mode os.FileMode, want os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	if mode.Perm() != want {
		return fmt.Errorf("%s has permissions %04o, want %04o", path, mode.Perm(), want)
	}
	return nil
}

func checkPort(port string) (bool, string) {
	listener, err := net.Listen("tcp", ":"+port)
	if err == nil {
		listener.Close()
		return true, "free"
	}
	client := &http.Client{Timeout: 2 * time.Second}
	resp, healthErr := client.Get("http://127.0.0.1:" + port + "/healthz")
	if healthErr != nil {
		return false, "port is busy and /healthz does not answer"
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return true, "in use by gorizon"
	}
	return false, fmt.Sprintf("port is busy and /healthz returned %d", resp.StatusCode)
}

func probeProvider(ctx context.Context, provider domain.Provider, proxies *proxy.State) (string, error) {
	parsed, err := url.Parse(provider.BaseURL)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid base url")
	}
	if provider.ProxyPoolID != nil {
		client := &http.Client{Transport: proxies, Timeout: 5 * time.Second}
		route := proxy.Route{ProviderID: provider.ID, PoolID: *provider.ProxyPoolID}
		req, err := http.NewRequestWithContext(proxy.WithRoute(ctx, route), http.MethodHead, provider.BaseURL, nil)
		if err != nil {
			return "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return "", fmt.Errorf("via proxy pool: %w", err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
		resp.Body.Close()
		return fmt.Sprintf("%s via proxy pool %d", parsed.Host, *provider.ProxyPoolID), nil
	}

	host := parsed.Hostname()
	port := parsed.Port()
	if port == "" {
		if parsed.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	address := net.JoinHostPort(host, port)
	if _, err := net.DefaultResolver.LookupHost(ctx, host); err != nil {
		return "", fmt.Errorf("dns: %w", err)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	dialCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	connection, err := dialer.DialContext(dialCtx, "tcp", address)
	if err != nil {
		return "", fmt.Errorf("tcp: %w", err)
	}
	if parsed.Scheme == "https" {
		tlsConn := tls.Client(connection, &tls.Config{ServerName: parsed.Hostname(), MinVersion: tls.VersionTLS12})
		if err := tlsConn.HandshakeContext(dialCtx); err != nil {
			connection.Close()
			return "", fmt.Errorf("tls: %w", err)
		}
		connection = tlsConn
	}
	connection.Close()
	if parsed.Scheme == "https" {
		return address + " (dns, tcp, tls ok)", nil
	}
	return address + " (dns, tcp ok)", nil
}

func commandBackup(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(errOut)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 1 {
		fmt.Fprintln(errOut, "usage: gorizon backup <file>")
		return 2
	}
	destination := flags.Arg(0)
	if _, err := os.Lstat(destination); err == nil {
		fmt.Fprintln(errOut, "backup: destination already exists")
		return 1
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(errOut, "backup:", err)
		return 1
	}
	source := filepath.Join(env("GORIZON_DATA_DIR", "./data"), "gorizon.db")
	if _, err := os.Stat(source); err != nil {
		fmt.Fprintln(errOut, "backup:", err)
		return 1
	}
	conn, err := db.Open(source)
	if err != nil {
		fmt.Fprintln(errOut, "backup:", err)
		return 1
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, destination); err != nil {
		fmt.Fprintln(errOut, "backup:", err)
		return 1
	}
	if err := os.Chmod(destination, 0o600); err != nil {
		fmt.Fprintln(errOut, "backup: set permissions:", err)
		return 1
	}
	fmt.Fprintln(out, destination)
	return 0
}

func commandResetPassword(args []string, in io.Reader, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("reset-admin-password", flag.ContinueOnError)
	flags.SetOutput(errOut)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	box, err := secretbox.New(os.Getenv("GORIZON_MASTER_KEY"))
	if err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	dataDir := env("GORIZON_DATA_DIR", "./data")
	dbPath := filepath.Join(dataDir, "gorizon.db")
	conn, err := db.OpenWrite(dbPath)
	if err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := store.EnsureMasterKeyCanary(ctx, conn, box); err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	fmt.Fprintln(errOut, "Reading the new password from stdin. Input is visible; use a secure terminal.")
	password, err := readPassword(in)
	if err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	if len(password) < 8 || len(password) > 72 {
		fmt.Fprintln(errOut, "reset-admin-password: password must be 8 to 72 bytes")
		return 1
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES ('admin_password_hash', ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(hash)); err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	var epoch int64
	_ = tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'admin_session_epoch'`).Scan(&epoch)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO settings (key, value) VALUES ('admin_session_epoch', ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value`, fmt.Sprint(epoch+1)); err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	if err := tx.Commit(); err != nil {
		fmt.Fprintln(errOut, "reset-admin-password:", err)
		return 1
	}
	fmt.Fprintln(out, "admin password updated; all sessions invalidated")
	return 0
}

// commandDisableTOTP recovers a lost authenticator. Access to the database file
// is the proof of ownership, so it asks for nothing else.
func commandDisableTOTP(args []string, out, errOut io.Writer) int {
	flags := flag.NewFlagSet("disable-2fa", flag.ContinueOnError)
	flags.SetOutput(errOut)
	if err := flags.Parse(args); err != nil {
		return 2
	}
	dbPath := filepath.Join(env("GORIZON_DATA_DIR", "./data"), "gorizon.db")
	if _, err := os.Stat(dbPath); err != nil {
		fmt.Fprintln(errOut, "disable-2fa:", err)
		return 1
	}
	conn, err := db.OpenWrite(dbPath)
	if err != nil {
		fmt.Fprintln(errOut, "disable-2fa:", err)
		return 1
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	wasOn, err := store.DisableAdminTOTP(ctx, conn)
	if err != nil {
		fmt.Fprintln(errOut, "disable-2fa:", err)
		return 1
	}
	if !wasOn {
		fmt.Fprintln(out, "two-factor authentication was already off")
		return 0
	}
	fmt.Fprintln(out, "two-factor authentication disabled")
	return 0
}

func readPassword(in io.Reader) (string, error) {
	reader := bufio.NewReader(io.LimitReader(in, 256))
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
