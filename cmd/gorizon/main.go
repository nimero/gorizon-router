// Command gorizon-router is the all-in-one router process.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/breaker"
	"gorizon-router/internal/budget"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/clientip"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/customroute"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/livetail"
	"gorizon-router/internal/metrics"
	"gorizon-router/internal/netguard"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/ratelimit"
	"gorizon-router/internal/requestlog"
	"gorizon-router/internal/responsecache"
	"gorizon-router/internal/retention"
	"gorizon-router/internal/router"
	"gorizon-router/internal/runtimepersist"
	"gorizon-router/internal/secretbox"
	"gorizon-router/internal/store"
	"gorizon-router/internal/translate"
	"gorizon-router/internal/videotask"
)

const shutdownTimeout = 30 * time.Second

func main() {
	setUmask()
	args := os.Args[1:]
	if len(args) > 0 && args[0] != "serve" {
		var code int
		switch args[0] {
		case "version":
			code = commandVersion(args[1:], os.Stdout)
		case "doctor":
			code = commandDoctor(args[1:], os.Stdout, os.Stderr)
		case "backup":
			code = commandBackup(args[1:], os.Stdout, os.Stderr)
		case "reset-admin-password":
			code = commandResetPassword(args[1:], os.Stdin, os.Stdout, os.Stderr)
		case "disable-2fa":
			code = commandDisableTOTP(args[1:], os.Stdout, os.Stderr)
		default:
			fmt.Fprintf(os.Stderr, "unknown command %q\nusage: gorizon [serve|version|doctor|backup <file>|reset-admin-password|disable-2fa]\n", args[0])
			code = 2
		}
		os.Exit(code)
	}
	if len(args) > 0 {
		args = args[1:]
	}
	if len(args) > 0 {
		fmt.Fprintf(os.Stderr, "usage: gorizon serve\n")
		os.Exit(2)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("gorizon: stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	translate.DefaultMaxTokens = envInt64("GORIZON_DEFAULT_MAX_TOKENS", 4096)
	dataDir, err := filepath.Abs(env("GORIZON_DATA_DIR", "./data"))
	if err != nil {
		return fmt.Errorf("resolve data dir: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	_ = os.Chmod(dataDir, 0o700)
	dbPath := filepath.Join(dataDir, "gorizon.db")
	conn, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	writeConn, err := db.OpenWrite(dbPath)
	if err != nil {
		return err
	}
	defer writeConn.Close()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Chmod(dbPath+suffix, 0o600)
	}

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if err := db.Migrate(signalCtx, conn); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	box, err := masterKey()
	if err != nil {
		return err
	}
	store.SetSecretBox(box)
	if err := store.EnsureMasterKeyCanary(signalCtx, conn, box); err != nil {
		if errors.Is(err, secretbox.ErrWrongKey) {
			fmt.Fprintln(os.Stderr, "[FATAL] Invalid GORIZON_MASTER_KEY for existing database.")
		}
		return fmt.Errorf("master key check: %w", err)
	}
	if migrated, err := store.EncryptLegacySecrets(signalCtx, conn, box); err != nil {
		return fmt.Errorf("encrypt legacy secrets: %w", err)
	} else if migrated > 0 {
		slog.Info("gorizon: encrypted legacy secrets", "rows", migrated)
		if err := store.ScrubPlaintextSecrets(signalCtx, conn); err != nil {
			return fmt.Errorf("scrub legacy secrets: %w", err)
		}
	}
	if err := bootstrapAdmin(signalCtx, conn); err != nil {
		return fmt.Errorf("bootstrap admin: %w", err)
	}

	hotConfig, err := store.LoadHotConfig(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	hot := cache.New()
	hot.Replace(cache.NewSnapshot(hotConfig.Models, hotConfig.ClientKeys, hotConfig.ProviderKeys, hotConfig.Providers, hotConfig.Combos))

	keys := keypool.NewRegistry(time.Now)
	keys.Sync(hotConfig.Providers, hotConfig.ProviderKeys)
	quotas := quota.NewRegistry(time.Now)
	quotas.Sync(hotConfig.ProviderKeys)
	quotaStates, err := store.LoadQuotaStates(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load quota states: %w", err)
	}
	quotas.Restore(quotaStates)
	limits := ratelimit.NewRegistry(time.Now)
	limits.Sync(hotConfig.ClientKeys)
	budgets := budget.New(time.Now)
	budgets.Sync(hotConfig.ClientKeys)

	proxyConfigs, err := store.LoadProxyState(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load proxies: %w", err)
	}
	proxies := proxy.NewState(proxyConfigs)
	proxyHealth := proxy.NewHealthChecker(proxies, 2*time.Second)

	adminAuth, err := store.LoadAdminAuth(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load admin auth: %w", err)
	}
	if adminAuth != nil && adminAuth.SetupRequired() {
		if token, _ := adminAuth.SetupToken(); token != "" {
			slog.Warn("gorizon: admin setup is required",
				"url", "http://localhost:"+env("GORIZON_PORT", "8080")+"/admin/setup?token="+token)
		}
	}
	go store.WatchAdminCredentials(signalCtx, conn, adminAuth, store.DefaultCredentialPoll)
	money, err := store.LoadCurrency(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load currency: %w", err)
	}
	routes, err := store.LoadCustomRoutes(signalCtx, conn)
	if err != nil {
		return fmt.Errorf("load custom routes: %w", err)
	}
	routeRegistry := customroute.NewRegistry()
	routeRegistry.Sync(routes)

	ttl := settingDuration(signalCtx, conn, "cache_ttl_seconds", 24*time.Hour)
	responses := responsecache.New(writeConn, ttl, time.Now, responsecache.Limits{
		MaxBytes: settingInt64(signalCtx, conn, "cache_max_bytes", responsecache.DefaultMaxBytes),
		MaxRows:  int(settingInt64(signalCtx, conn, "cache_max_rows", int64(responsecache.DefaultMaxRows))),
	})
	live := livetail.NewHub()
	video := videotask.NewStore(writeConn)
	writer := requestlog.NewWriter(writeConn, 2048, 256, time.Second)

	trustedProxyList := envList("GORIZON_TRUSTED_PROXIES")
	if len(trustedProxyList) == 0 {
		trustedProxyList = settingList(signalCtx, conn, "trusted_proxies")
	}
	trustedProxies, err := clientip.New(strings.Join(trustedProxyList, ","))
	if err != nil {
		return fmt.Errorf("trusted proxies: %w", err)
	}

	trustedOrigins := envList("GORIZON_TRUSTED_ORIGINS")
	if len(trustedOrigins) == 0 {
		trustedOrigins = settingList(signalCtx, conn, "trusted_origins")
	}
	corsOrigins := envList("GORIZON_CORS_ALLOWED_ORIGINS")
	if len(corsOrigins) == 0 {
		corsOrigins = settingList(signalCtx, conn, "cors_allowed_origins")
	}

	routerServer := router.New(router.Deps{
		Cache:   hot,
		Keys:    keys,
		Quotas:  quotas,
		Proxies: proxies,
		Breaker: breaker.New(breaker.Config{
			Failures: int(envInt64("GORIZON_BREAKER_FAILURES", 5)),
			Window:   time.Duration(envInt64("GORIZON_BREAKER_WINDOW", 60)) * time.Second,
			Base:     time.Duration(envInt64("GORIZON_BREAKER_BASE", 30)) * time.Second,
			Max:      time.Duration(envInt64("GORIZON_BREAKER_MAX", 600)) * time.Second,
		}, time.Now),
		Metrics:              metrics.New(),
		MetricsToken:         os.Getenv("GORIZON_METRICS_TOKEN"),
		DisableDiagnostics:   strings.EqualFold(strings.TrimSpace(os.Getenv("GORIZON_DIAGNOSTIC_HEADERS")), "false"),
		Now:                  time.Now,
		CustomBodyLimit:      envInt64("GORIZON_MAX_CUSTOM_BODY_MB", 512) << 20,
		MaxInflightBodyBytes: envInt64("GORIZON_MAX_INFLIGHT_BODY_MB", 512) << 20,
		Responses:            responses,
		Limits:               limits,
		Budget:               budgets,
		Logs:                 writer,
		Money:                money,
		Video:                video,
		Routes:               routeRegistry,
		Live:                 live,
		Admin:                adminAuth,
		SkippedRows:          hotConfig.Skipped,
		CookieSecure:         envBool("GORIZON_COOKIE_SECURE", false),
		ClientIP:             trustedProxies,
		TrustedOrigins:       trustedOrigins,
		CORSOrigins:          corsOrigins,
		DB:                   conn,
		DBWrite:              writeConn,
	})
	handler := http.Handler(routerServer)

	workCtx, stopWork := context.WithCancel(context.Background())
	defer stopWork()
	var workers sync.WaitGroup
	start := func(work func(context.Context)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			work(workCtx)
		}()
	}
	start(writer.Run)
	start(runtimepersist.NewWriter(writeConn, keys, quotas, budgets, 0).Run)
	start(retention.NewWorker(writeConn, time.Hour).Run)
	start(func(ctx context.Context) { proxyHealth.Run(ctx, proxy.DefaultHealthInterval) })

	probeClient := &http.Client{Transport: proxies, Timeout: 10 * time.Second, CheckRedirect: netguard.SameOriginRedirect}
	poller := quota.NewPoller(quotas, probeClient, time.Minute)
	start(func(ctx context.Context) {
		poller.Run(ctx, func() ([]domain.Provider, []domain.ProviderKey) {
			return hot.ListProviders(), hot.ListProviderKeys()
		})
	})
	syncer := currency.NewSyncer(netguard.Client(15*time.Second), func(ctx context.Context) (currency.SyncConfig, error) {
		return currencySyncConfig(ctx, conn)
	}, 0, routerServer.CurrencyBase, func(ctx context.Context, converter *currency.Converter, at time.Time) error {
		if err := store.SaveCurrencySync(ctx, writeConn, converter, at); err != nil {
			return err
		}
		routerServer.SetCurrency(converter)
		return nil
	})
	routerServer.SetCurrencySync(syncer)
	start(syncer.Run)

	srv := &http.Server{
		Addr:              listenAddress(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       5 * time.Minute,
		IdleTimeout:       120 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("gorizon: listening", "addr", srv.Addr, "data_dir", dataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	pprofSrv, err := startPprof()
	if err != nil {
		stopWork()
		waitForWorkers(&workers, shutdownTimeout)
		return err
	}
	if pprofSrv != nil {
		defer pprofSrv.Close()
	}

	select {
	case err := <-serverErr:
		stopWork()
		waitForWorkers(&workers, shutdownTimeout)
		return fmt.Errorf("http server: %w", err)
	case <-signalCtx.Done():
		slog.Info("gorizon: shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("gorizon: graceful shutdown timed out, closing connections", "error", err)
		_ = srv.Close()
	}

	stopWork()
	waitForWorkers(&workers, shutdownTimeout)
	responses.Wait()
	if _, err := conn.ExecContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		slog.Warn("gorizon: wal checkpoint failed", "error", err)
	}
	slog.Info("gorizon: stopped")
	return nil
}

// listenAddress binds every interface unless GORIZON_LISTEN_ADDR narrows it,
// which keeps a bare-metal install from exposing the admin UI to the LAN.
func listenAddress() string {
	return net.JoinHostPort(env("GORIZON_LISTEN_ADDR", "0.0.0.0"), env("GORIZON_PORT", "8080"))
}

// startPprof serves profiles on a loopback address; a non-loopback address is
// rejected because profiles expose memory and goroutines.
func startPprof() (*http.Server, error) {
	addr := strings.TrimSpace(os.Getenv("GORIZON_PPROF_ADDR"))
	if addr == "" {
		return nil, nil
	}
	if err := validatePprofAddr(addr); err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		slog.Info("gorizon: pprof listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("gorizon: pprof server stopped", "error", err)
		}
	}()
	return srv, nil
}

func validatePprofAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("GORIZON_PPROF_ADDR must be host:port: %w", err)
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return fmt.Errorf("GORIZON_PPROF_ADDR host must be an IP address")
	}
	if !ip.IsLoopback() {
		return fmt.Errorf("GORIZON_PPROF_ADDR must bind to a loopback address")
	}
	return nil
}

func waitForWorkers(workers *sync.WaitGroup, timeout time.Duration) {
	done := make(chan struct{})
	go func() {
		workers.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		slog.Warn("gorizon: background workers did not stop in time")
	}
}

func masterKey() (*secretbox.Box, error) {
	box, err := secretbox.New(os.Getenv("GORIZON_MASTER_KEY"))
	if err == nil {
		return box, nil
	}
	if errors.Is(err, secretbox.ErrWrongKey) {
		fmt.Fprintln(os.Stderr, "[FATAL] Invalid GORIZON_MASTER_KEY for existing database.")
		return nil, err
	}
	fmt.Fprintln(os.Stderr, `[FATAL] GORIZON_MASTER_KEY is required to encrypt provider API keys and proxy credentials in SQLite.
How to generate a secure 256-bit master key:
  openssl rand -hex 32
Then export it before starting gorizon-router:
  export GORIZON_MASTER_KEY="<your-64-char-hex-key>"
Pass the same key on every start: it decrypts the existing database.`)
	return nil, fmt.Errorf("master key: %w", err)
}

func bootstrapAdmin(ctx context.Context, conn *sql.DB) error {
	hash, err := store.GetSetting(ctx, conn, "admin_password_hash")
	if err != nil {
		return err
	}
	secret, err := store.GetSetting(ctx, conn, "admin_jwt_secret")
	if err != nil {
		return err
	}
	if secret == "" {
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return fmt.Errorf("generate admin jwt secret: %w", err)
		}
		secret = base64.RawURLEncoding.EncodeToString(buf)
	}
	if !secretbox.IsSealed(secret) {
		sealed, err := store.SealAdminJWTSecret(secret)
		if err != nil {
			return fmt.Errorf("encrypt admin jwt secret: %w", err)
		}
		if err := store.SetSetting(ctx, conn, "admin_jwt_secret", sealed); err != nil {
			return err
		}
	}
	if hash != "" {
		return nil
	}
	password := os.Getenv("GORIZON_ADMIN_PASSWORD")
	if password == "" {
		slog.Warn("gorizon: admin password is not configured; use the setup link printed at startup or set GORIZON_ADMIN_PASSWORD on the first start")
		return nil
	}
	digest, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}
	return store.SetSetting(ctx, conn, "admin_password_hash", string(digest))
}

func settingDuration(ctx context.Context, conn *sql.DB, key string, fallback time.Duration) time.Duration {
	raw, err := store.GetSetting(ctx, conn, key)
	if err != nil || raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return time.Duration(value) * time.Second
}

func settingInt64(ctx context.Context, conn *sql.DB, key string, fallback int64) int64 {
	raw, err := store.GetSetting(ctx, conn, key)
	if err != nil || raw == "" {
		return fallback
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func currencySyncConfig(ctx context.Context, conn *sql.DB) (currency.SyncConfig, error) {
	if raw, err := store.GetSetting(ctx, conn, "currency_sync"); err == nil && strings.TrimSpace(raw) != "" {
		return currency.ParseSyncConfig(raw)
	}
	url := os.Getenv("GORIZON_CURRENCY_SYNC_URL")
	if url == "" {
		url, _ = store.GetSetting(ctx, conn, "currency_sync_url")
	}
	if url == "" {
		return currency.SyncConfig{}, nil
	}
	format := os.Getenv("GORIZON_CURRENCY_SYNC_FORMAT")
	if format == "" {
		format = "json"
	}
	cfg := currency.SyncConfig{URL: url, Format: format}
	if err := cfg.Validate(); err != nil {
		return currency.SyncConfig{}, err
	}
	return cfg, nil
}
func envInt64(key string, fallback int64) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(os.Getenv(key)), 10, 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if value == "" {
		return fallback
	}
	return value == "1" || value == "true" || value == "yes"
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envList(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	return splitList(raw)
}

// settingList reads a JSON array or comma-separated setting when the
// environment is empty; changes apply on the next start.
func settingList(ctx context.Context, conn *sql.DB, key string) []string {
	raw, err := store.GetSetting(ctx, conn, key)
	if err != nil || strings.TrimSpace(raw) == "" {
		return nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err == nil {
		return values
	}
	return splitList(raw)
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
