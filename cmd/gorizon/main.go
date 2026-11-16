// Command gorizon-router is the all-in-one router process.
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/budget"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/customroute"
	"gorizon-router/internal/db"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/livetail"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/ratelimit"
	"gorizon-router/internal/requestlog"
	"gorizon-router/internal/responsecache"
	"gorizon-router/internal/retention"
	"gorizon-router/internal/router"
	"gorizon-router/internal/runtimepersist"
	"gorizon-router/internal/store"
	"gorizon-router/internal/videotask"
)

const shutdownTimeout = 30 * time.Second

func main() {
	setUmask()
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	if err := run(); err != nil {
		slog.Error("gorizon: stopped with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	dataDir := env("GORIZON_DATA_DIR", "./data")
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
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Chmod(dbPath+suffix, 0o600)
	}

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	if err := db.Migrate(signalCtx, conn); err != nil {
		return fmt.Errorf("migrate: %w", err)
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
	responses := responsecache.New(conn, ttl, time.Now, responsecache.Limits{
		MaxBytes: settingInt64(signalCtx, conn, "cache_max_bytes", responsecache.DefaultMaxBytes),
		MaxRows:  int(settingInt64(signalCtx, conn, "cache_max_rows", int64(responsecache.DefaultMaxRows))),
	})
	live := livetail.NewHub()
	video := videotask.NewStore(conn)
	writer := requestlog.NewWriter(conn, 2048, 256, time.Second)

	handler := router.New(router.Deps{
		Cache:        hot,
		Keys:         keys,
		Quotas:       quotas,
		Proxies:      proxies,
		Now:          time.Now,
		Responses:    responses,
		Limits:       limits,
		Budget:       budgets,
		Logs:         writer,
		Money:        money,
		Video:        video,
		Routes:       routeRegistry,
		Live:         live,
		Admin:        adminAuth,
		CookieSecure: envBool("GORIZON_COOKIE_SECURE", false),
		DB:           conn,
	})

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
	start(runtimepersist.NewWriter(conn, keys, quotas, budgets, 0).Run)
	start(retention.NewWorker(conn, time.Hour).Run)
	start(func(ctx context.Context) { proxyHealth.Run(ctx, proxy.DefaultHealthInterval) })

	probeClient := &http.Client{Transport: proxies, Timeout: 10 * time.Second}
	probes := map[string]quota.Probe{
		"openrouter": quota.OpenRouterProbe{Client: probeClient},
		"deepseek":   quota.DeepSeekProbe{Client: probeClient},
	}
	poller := quota.NewPoller(quotas, probes, 0)
	start(func(ctx context.Context) {
		poller.Run(ctx, func() ([]domain.Provider, []domain.ProviderKey) {
			return hot.ListProviders(), hot.ListProviderKeys()
		})
	})
	if syncURL := currencySyncURL(signalCtx, conn); syncURL != "" {
		syncer := currency.NewSyncer(&http.Client{Timeout: 10 * time.Second}, syncURL, 0, func(ctx context.Context, converter *currency.Converter) error {
			return store.SaveCurrency(ctx, conn, converter)
		})
		start(syncer.Run)
	}

	srv := &http.Server{
		Addr:              ":" + env("GORIZON_PORT", "8080"),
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
	if _, err := conn.ExecContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		slog.Warn("gorizon: wal checkpoint failed", "error", err)
	}
	slog.Info("gorizon: stopped")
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
		if err := store.SetSetting(ctx, conn, "admin_jwt_secret", base64.RawURLEncoding.EncodeToString(buf)); err != nil {
			return err
		}
	}
	if hash != "" {
		return nil
	}
	password := os.Getenv("GORIZON_ADMIN_PASSWORD")
	if password == "" {
		slog.Warn("gorizon: admin login is disabled, set GORIZON_ADMIN_PASSWORD for the first start")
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

func currencySyncURL(ctx context.Context, conn *sql.DB) string {
	if value := os.Getenv("GORIZON_CURRENCY_SYNC_URL"); value != "" {
		return value
	}
	value, err := store.GetSetting(ctx, conn, "currency_sync_url")
	if err != nil {
		return ""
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
