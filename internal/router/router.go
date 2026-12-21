// Package router is the HTTP boundary: client authentication, /v1/models,
// and the streaming proxy that carries requests to providers.
package router

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/breaker"
	"gorizon-router/internal/budget"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/clientip"
	"gorizon-router/internal/compress"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/livetail"
	"gorizon-router/internal/metrics"
	"gorizon-router/internal/netguard"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/ratelimit"
	"gorizon-router/internal/requestid"
	"gorizon-router/internal/requestlog"
	"gorizon-router/internal/responsecache"
	"gorizon-router/internal/store"
	"gorizon-router/internal/translate"
	"gorizon-router/internal/videotask"
	"gorizon-router/internal/webui"
)

const (
	defaultFirstByteTimeout      = 10 * time.Second
	defaultUpstreamTimeout       = 5 * time.Minute
	defaultUpstreamHeaderTimeout = 60 * time.Second
	defaultStreamIdleTimeout     = 90 * time.Second
	defaultProbeTimeout          = 10 * time.Second
	defaultCustomBodyLimit       = 512 << 20
	defaultInflightBodyBytes     = 512 << 20
)

// newUpstreamClient follows only same-origin redirects. A provider key in
// x-api-key or x-goog-api-key would otherwise survive a cross-host redirect.
func newUpstreamClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport:     transport,
		CheckRedirect: netguard.SameOriginRedirect,
	}
}

// CurrencySyncer refreshes the configured rate source on demand.
type CurrencySyncer interface {
	SyncOnce(context.Context) error
	// Configured reports a source URL without fetching it.
	Configured(context.Context) bool
}

// Deps are the router's collaborators.
type Deps struct {
	Cache                 *cache.Cache
	Keys                  *keypool.Registry
	Quotas                *quota.Registry
	Proxies               *proxy.State
	Client                *http.Client
	Now                   func() time.Time
	FirstByteTimeout      time.Duration
	UpstreamTimeout       time.Duration
	UpstreamHeaderTimeout time.Duration
	StreamIdleTimeout     time.Duration
	// ProbeTimeout bounds the admin balance-probe test; zero means 10s.
	ProbeTimeout         time.Duration
	CustomBodyLimit      int64
	MaxInflightBodyBytes int64
	Responses            *responsecache.Cache
	Limits               *ratelimit.Registry
	Budget               *budget.Ledger
	Logs                 *requestlog.Writer
	Money                *currency.Converter
	Video                *videotask.Store
	Routes               *customroute.Registry
	Live                 *livetail.Hub
	Admin                *adminauth.Auth
	Breaker              *breaker.Breaker
	Metrics              *metrics.Registry
	MetricsToken         string
	DisableDiagnostics   bool
	SkippedRows          int
	CookieSecure         bool
	ClientIP             *clientip.Resolver
	TrustedOrigins       []string
	CORSOrigins          []string
	DB                   *sql.DB
	DBWrite              *sql.DB
}

// Server serves the /v1 API.
type Server struct {
	totpMu              sync.Mutex
	totpPending         pendingTOTP
	cache               *cache.Cache
	keys                *keypool.Registry
	quotas              *quota.Registry
	proxies             *proxy.State
	client              *http.Client
	now                 func() time.Time
	firstByte           time.Duration
	upstream            time.Duration
	headerTimeout       time.Duration
	streamIdle          time.Duration
	routing             routingOverrides
	breakerBase         breaker.Config
	probeTimeout        time.Duration
	customBody          int64
	bodyLimiter         *bodyLimiter
	responses           *responsecache.Cache
	limits              *ratelimit.Registry
	budget              *budget.Ledger
	logs                *requestlog.Writer
	money               *currency.Converter
	currencySync        CurrencySyncer
	video               *videotask.Store
	routes              *customroute.Registry
	live                *livetail.Hub
	adminAuth           *adminauth.Auth
	breaker             *breaker.Breaker
	metrics             *metrics.Registry
	metricsToken        string
	disabledDiagnostics bool
	cookieSecure        bool
	clientIP            *clientip.Resolver
	trustedOrigin       []string
	corsOrigins         []string
	db                  *sql.DB
	dbWrite             *sql.DB
	handler             http.Handler
	started             time.Time

	skippedRows atomic.Int64

	reloadMu    sync.Mutex
	comboMu     sync.Mutex
	comboWeight map[string][]int

	statsMu        sync.Mutex
	ttftEWMA       map[int64]time.Duration
	completionEWMA map[int64]float64

	moneyMu sync.RWMutex
}

var proxyPaths = []string{
	"/v1/chat/completions",
	"/v1/completions",
	"/v1/embeddings",
	"/v1/rerank",
	"/v1/messages",
	"/v1/audio/speech",
	"/v1/audio/transcriptions",
	"/v1/audio/translations",
	"/v1/images/generations",
	"/v1/images/edits",
}

func serverHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "gorizon")
		next.ServeHTTP(w, r)
	})
}

// New builds the HTTP handler.
func New(d Deps) *Server {
	s := &Server{
		cache:               d.Cache,
		keys:                d.Keys,
		quotas:              d.Quotas,
		proxies:             d.Proxies,
		client:              d.Client,
		now:                 d.Now,
		firstByte:           d.FirstByteTimeout,
		upstream:            d.UpstreamTimeout,
		headerTimeout:       d.UpstreamHeaderTimeout,
		streamIdle:          d.StreamIdleTimeout,
		probeTimeout:        d.ProbeTimeout,
		customBody:          d.CustomBodyLimit,
		bodyLimiter:         newBodyLimiter(defaultInflightBodyBytes),
		responses:           d.Responses,
		limits:              d.Limits,
		budget:              d.Budget,
		logs:                d.Logs,
		money:               d.Money,
		video:               d.Video,
		routes:              d.Routes,
		live:                d.Live,
		adminAuth:           d.Admin,
		breaker:             d.Breaker,
		metrics:             d.Metrics,
		metricsToken:        d.MetricsToken,
		disabledDiagnostics: d.DisableDiagnostics,
		skippedRows:         atomic.Int64{},
		cookieSecure:        d.CookieSecure,
		clientIP:            d.ClientIP,
		trustedOrigin:       normalizeOrigins(d.TrustedOrigins),
		corsOrigins:         normalizeOrigins(d.CORSOrigins),
		db:                  d.DB,
		dbWrite:             d.DBWrite,
		started:             time.Now(),
		comboWeight:         map[string][]int{},
		ttftEWMA:            map[int64]time.Duration{},
		completionEWMA:      map[int64]float64{},
	}
	s.skippedRows.Store(int64(d.SkippedRows))
	if s.breaker != nil {
		s.breakerBase = s.breaker.Config()
	}
	if s.metrics == nil {
		s.metrics = metrics.New()
	}
	if s.client == nil {
		s.client = newUpstreamClient(d.Proxies)
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.firstByte <= 0 {
		s.firstByte = defaultFirstByteTimeout
	}
	if s.upstream <= 0 {
		s.upstream = defaultUpstreamTimeout
	}
	if s.headerTimeout <= 0 {
		s.headerTimeout = defaultUpstreamHeaderTimeout
	}
	if s.probeTimeout <= 0 {
		s.probeTimeout = defaultProbeTimeout
	}
	if s.streamIdle <= 0 {
		s.streamIdle = defaultStreamIdleTimeout
	}
	if s.customBody <= 0 {
		s.customBody = defaultCustomBodyLimit
	}
	if d.MaxInflightBodyBytes > 0 {
		s.bodyLimiter = newBodyLimiter(d.MaxInflightBodyBytes)
	}
	if s.clientIP == nil {
		resolver, err := clientip.New("")
		if err != nil {
			// The default loopback list is valid; keep the server usable if a
			// custom list was rejected earlier.
			resolver = &clientip.Resolver{}
		}
		s.clientIP = resolver
	}

	mux := chi.NewRouter()
	mux.Use(serverHeader)
	mux.Use(adminSecurityHeaders)
	mux.Use(s.attachRequestID)
	mux.Use(s.diagnosticDefaults)
	mux.Get("/healthz", s.handleHealthz)
	mux.Get("/metrics", s.handleMetrics)
	mux.Get("/v1/models", s.withClientKey(s.handleModels))
	for _, path := range proxyPaths {
		mux.Post(path, s.withClientKey(s.handleProxy))
	}
	mux.Post("/v1/video/generations", s.withClientKey(s.handleVideoCreate))
	mux.Get("/v1/video/generations/{taskID}", s.withClientKey(s.handleVideoStatus))
	mux.Post("/v1/responses", s.withClientKey(s.handleResponses))
	mux.Handle("/custom/*", s.withClientKey(s.handleCustom))
	mux.Get("/admin/logs/stream", s.handleLiveLogs)
	mux.Get("/admin/setup", s.handleAdminSetupPage)
	mux.Post("/admin/setup", s.handleAdminSetup)
	mux.Post("/admin/login", s.handleAdminLogin)
	mux.Post("/admin/logout", s.handleAdminLogout)
	mux.Get("/admin/session", s.handleAdminSession)
	mux.Get("/admin/status", s.handleAdminStatus)
	mux.Get("/admin/logs", s.handleAdminLogs)
	mux.Get("/admin/providers", s.handleAdminProviders)
	mux.Get("/admin/compat-presets", s.handleAdminCompatPresets)
	mux.Get("/admin/balance-probe/presets", s.handleAdminBalanceProbePresets)
	mux.Post("/admin/currency/sync", s.handleAdminCurrencySync)
	mux.Post("/admin/providers", s.handleAdminProviderCreate)
	mux.Put("/admin/providers/{providerID}", s.handleAdminProviderUpdate)
	mux.Patch("/admin/providers/{providerID}", s.handleAdminProviderPatch)
	mux.Delete("/admin/providers/{providerID}", s.handleAdminProviderDelete)
	mux.Post("/admin/providers/{providerID}/keys", s.handleAdminProviderKeyCreate)
	mux.Put("/admin/providers/{providerID}/keys/{keyID}", s.handleAdminProviderKeyUpdate)
	mux.Patch("/admin/providers/{providerID}/keys/{keyID}", s.handleAdminProviderKeyPatch)
	mux.Put("/admin/providers/{providerID}/keys/{keyID}/quota", s.handleAdminProviderKeyQuota)
	mux.Delete("/admin/providers/{providerID}/keys/{keyID}", s.handleAdminProviderKeyDelete)
	mux.Post("/admin/providers/{providerID}/models", s.handleAdminModelCreate)
	mux.Put("/admin/providers/{providerID}/models/{modelID}", s.handleAdminModelUpdate)
	mux.Delete("/admin/providers/{providerID}/models/{modelID}", s.handleAdminModelDelete)
	mux.Delete("/admin/providers/{providerID}/models", s.handleAdminModelsDeleteAll)
	mux.Post("/admin/providers/{providerID}/models/sync", s.handleAdminModelSync)
	mux.Post("/admin/providers/{providerID}/models/{modelID}/check", s.handleAdminModelCheck)
	mux.Post("/admin/backup", s.handleAdminBackup)
	mux.Post("/admin/export", s.handleAdminExport)
	mux.Post("/admin/import", s.handleAdminImport)
	mux.Get("/admin/usage", s.handleAdminUsage)
	mux.Post("/admin/providers/{providerID}/models/reset-currency", s.handleAdminModelCurrencyReset)
	mux.Post("/admin/providers/{providerID}/balance-probe/test", s.handleAdminBalanceProbeTest)
	mux.Get("/admin/quotas", s.handleAdminQuotas)
	mux.Get("/admin/client-keys", s.handleAdminClientKeys)
	mux.Post("/admin/client-keys", s.handleAdminClientKeyCreate)
	mux.Put("/admin/client-keys/{keyID}", s.handleAdminClientKeyUpdate)
	mux.Patch("/admin/client-keys/{keyID}", s.handleAdminClientKeySetActive)
	mux.Post("/admin/client-keys/{keyID}/reissue", s.handleAdminClientKeyReissue)
	mux.Delete("/admin/client-keys/{keyID}", s.handleAdminClientKeyDelete)
	mux.Get("/admin/combos", s.handleAdminCombos)
	mux.Post("/admin/combos", s.handleAdminComboCreate)
	mux.Put("/admin/combos/{comboID}", s.handleAdminComboUpdate)
	mux.Delete("/admin/combos/{comboID}", s.handleAdminComboDelete)
	mux.Get("/admin/proxies", s.handleAdminProxies)
	mux.Post("/admin/proxy-pools", s.handleAdminProxyPoolCreate)
	mux.Put("/admin/proxy-pools/{poolID}", s.handleAdminProxyPoolUpdate)
	mux.Delete("/admin/proxy-pools/{poolID}", s.handleAdminProxyPoolDelete)
	mux.Post("/admin/proxy-pools/{poolID}/ping", s.handleAdminProxyPing)
	mux.Post("/admin/proxy-pools/{poolID}/proxies/import", s.handleAdminProxyImport)
	mux.Put("/admin/proxy-pools/{poolID}/proxies/{proxyID}", s.handleAdminProxyUpdate)
	mux.Delete("/admin/proxy-pools/{poolID}/proxies/{proxyID}", s.handleAdminProxyDelete)
	mux.Delete("/admin/cache", s.handleAdminCacheClear)
	mux.Get("/admin/settings", s.handleAdminSettings)
	mux.Post("/admin/settings", s.handleAdminSettingCreate)
	mux.Put("/admin/settings/ui_language", s.handleAdminLanguage)
	mux.Put("/admin/settings/{key}", s.handleAdminSettingUpdate)
	mux.Delete("/admin/settings/{key}", s.handleAdminSettingDelete)
	mux.Put("/admin/password", s.handleAdminPasswordChange)
	mux.Get("/admin/2fa", s.handleAdminTOTPStatus)
	mux.Post("/admin/2fa/setup", s.handleAdminTOTPSetup)
	mux.Post("/admin/2fa/enable", s.handleAdminTOTPEnable)
	mux.Post("/admin/2fa/disable", s.handleAdminTOTPDisable)
	mux.Post("/admin/providers/{providerID}/keys/{keyID}/reset", s.handleAdminKeyReset)
	mux.Post("/admin/providers/{providerID}/breaker/reset", s.handleAdminBreakerReset)
	mux.Get("/admin", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/admin/", http.StatusFound)
	})
	mux.Handle("/admin/*", http.StripPrefix("/admin/", webui.Handler()))
	s.handler = s.corsMiddleware(s.resolveClientIP(mux))
	if err := s.applyRoutingSettings(context.Background()); err != nil {
		slog.Warn("router: routing settings unavailable, using defaults", "error", err)
	}
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// SetCurrency swaps the billing converter without a restart.
func (s *Server) SetCurrency(converter *currency.Converter) {
	s.moneyMu.Lock()
	s.money = converter
	s.moneyMu.Unlock()
}

// CurrencyBase returns the current billing base currency.
func (s *Server) CurrencyBase() string {
	s.moneyMu.RLock()
	defer s.moneyMu.RUnlock()
	if s.money == nil {
		return "USD"
	}
	return s.money.Base()
}

// SetCurrencySync installs the on-demand rate refresh worker.
func (s *Server) SetCurrencySync(syncer CurrencySyncer) {
	s.currencySync = syncer
}

// writeDB returns the dedicated write pool when configured, so admin writes
// never contend with reads on the general pool.
func (s *Server) writeDB() *sql.DB {
	if s.dbWrite != nil {
		return s.dbWrite
	}
	return s.db
}

// reload republishes the hot snapshot and syncs the runtime registries after an
// admin write. It never touches proxy topology; proxy changes use their own path.
func (s *Server) reload(ctx context.Context) error {
	if s.db == nil {
		return errors.New("router: reload requires a database")
	}
	// Serialize snapshot reads and publication: a stale read must not be
	// published after a newer admin write and win the last-writer race.
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	cfg, err := store.LoadHotConfig(ctx, s.db)
	if err != nil {
		return err
	}
	s.cache.Replace(cache.NewSnapshot(cfg.Models, cfg.ClientKeys, cfg.ProviderKeys, cfg.Providers, cfg.Combos))
	s.skippedRows.Store(int64(cfg.Skipped))
	if converter, err := store.LoadCurrency(ctx, s.db); err == nil {
		s.SetCurrency(converter)
	}
	if s.keys != nil {
		s.keys.Sync(cfg.Providers, cfg.ProviderKeys)
	}
	if s.quotas != nil {
		s.quotas.Sync(cfg.ProviderKeys)
	}
	if s.limits != nil {
		s.limits.Sync(cfg.ClientKeys)
	}
	if s.responses != nil {
		ttl, budgets, err := store.LoadCacheSettings(ctx, s.db)
		if err != nil {
			return err
		}
		s.responses.Configure(ttl, budgets)
	}
	if s.budget != nil {
		s.budget.Sync(cfg.ClientKeys)
	}
	if err := s.applyRoutingSettings(ctx); err != nil {
		return err
	}
	if s.routes != nil {
		routes, err := store.LoadCustomRoutes(ctx, s.db)
		if err != nil {
			return err
		}
		s.routes.Sync(routes)
	}
	if s.money != nil {
		money, err := store.LoadCurrency(ctx, s.db)
		if err != nil {
			return err
		}
		s.moneyMu.Lock()
		s.money = money
		s.moneyMu.Unlock()
	}
	return nil
}

type authedHandler func(http.ResponseWriter, *http.Request, domain.ClientKey)

func (s *Server) resolveClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(clientip.With(r.Context(), s.clientIP.ClientIP(r.RemoteAddr, r.Header)))
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withClientKey(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.metrics.InflightAdd(1)
		defer s.metrics.InflightAdd(-1)
		key, ok := s.clientKey(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid_api_key", "invalid API key")
			return
		}
		if key.Expired(s.now()) {
			s.logRejection(key, r, "", "chat", false, http.StatusUnauthorized, "client key expired", time.Now())
			writeError(w, http.StatusUnauthorized, "api_key_expired", "this API key has expired")
			return
		}
		ip := clientip.From(r.Context())
		if !key.AllowsIP(ip) {
			s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), "", "chat", false, nil,
				http.StatusForbidden, false, 0, 0, 0, "client ip is not allowed for this key", time.Now())
			writeError(w, http.StatusForbidden, "ip_not_allowed", "IP not allowed for this API key")
			return
		}
		budgetExhausted := false
		if s.budget != nil {
			budgetExhausted = key.BudgetLimit > 0 && s.budget.Used(key.ID) >= key.BudgetLimit
		} else {
			budgetExhausted = key.BudgetExhausted()
		}
		if budgetExhausted {
			s.logRejection(key, r, "", "chat", false, http.StatusPaymentRequired, "client key budget exhausted", time.Now())
			writeError(w, http.StatusPaymentRequired, "budget_exhausted", "client key budget exhausted")
			return
		}
		if s.limits != nil && !s.limits.Allow(key) {
			s.logRejection(key, r, "", "chat", false, http.StatusTooManyRequests, "client key rate limit exceeded", time.Now())
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "rate_limit_exceeded", "client key rate limit exceeded")
			return
		}
		next(w, r, key)
	}
}

func (s *Server) clientKey(r *http.Request) (domain.ClientKey, bool) {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" {
		raw = r.Header.Get("x-api-key")
	}
	if raw == "" {
		return domain.ClientKey{}, false
	}
	sum := sha256.Sum256([]byte(raw))
	return s.cache.ClientKey(hex.EncodeToString(sum[:]))
}

type modelObject struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	models, ok := s.cache.ModelsForClient(key.KeyHash)
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid_api_key", "invalid API key")
		return
	}
	data := make([]modelObject, 0, len(models)+len(s.cache.ListCombos()))
	shared := map[string]int{}
	for _, m := range models {
		shared[m.PublicID()]++
	}
	listed := map[string]bool{}
	for _, m := range models {
		owner := "provider"
		if p, ok := s.cache.Provider(m.ProviderID); ok {
			owner = p.Type
			if shared[m.PublicID()] > 1 {
				data = append(data, modelObject{ID: cache.ProviderSlug(p.Name) + "/" + m.PublicID(), Object: "model", OwnedBy: owner})
			}
		}
		if !listed[m.PublicID()] {
			listed[m.PublicID()] = true
			data = append(data, modelObject{ID: m.PublicID(), Object: "model", OwnedBy: owner})
		}
	}
	for _, combo := range s.cache.ListCombos() {
		if key.AllowsModel(combo.Name) {
			data = append(data, modelObject{ID: combo.Name, Object: "model", OwnedBy: "combo"})
		}
	}
	sort.SliceStable(data, func(i, j int) bool { return data[i].ID < data[j].ID })
	if r.Header.Get("anthropic-version") != "" {
		writeAnthropicModels(w, data)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

// writeAnthropicModels answers GET /v1/models in the shape the Anthropic SDK
// expects when the request carries anthropic-version.
func writeAnthropicModels(w http.ResponseWriter, models []modelObject) {
	data := make([]map[string]any, 0, len(models))
	for _, model := range models {
		data = append(data, map[string]any{
			"type":         "model",
			"id":           model.ID,
			"display_name": model.ID,
			"created_at":   model.Created,
		})
	}
	payload := map[string]any{"data": data, "has_more": false}
	if len(data) > 0 {
		payload["first_id"] = data[0]["id"]
		payload["last_id"] = data[len(data)-1]["id"]
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) handleProxy(w http.ResponseWriter, r *http.Request, key domain.ClientKey) {
	start := time.Now()
	modality := modalityForPath(r.URL.Path)
	body, shape, cleanup, err := readBody(r, s.bodyLimiter)
	defer cleanup()
	shape.ClientPath = r.URL.Path
	shape.ClientProtocol = protocolForPath(r.URL.Path)
	if err != nil {
		if errors.Is(err, errServerBusy) {
			w.Header().Set("Retry-After", "1")
			s.logRejection(key, r, "", modality, false, http.StatusServiceUnavailable, err.Error(), start)
			writeError(w, http.StatusServiceUnavailable, "server_busy", "the server is buffering too many request bodies")
			return
		}
		s.logRejection(key, r, "", modality, false, http.StatusBadRequest, err.Error(), start)
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if shape.Model == "" {
		s.logRejection(key, r, "", modality, shape.Stream, http.StatusBadRequest, "model is required", start)
		writeError(w, http.StatusBadRequest, "invalid_request", "model is required")
		return
	}
	if !s.allowsModel(key, shape.Model) {
		s.logRejection(key, r, shape.Model, modality, shape.Stream, http.StatusForbidden, "this key may not call "+shape.Model, start)
		writeError(w, http.StatusForbidden, "model_not_allowed", "this key may not call "+shape.Model)
		return
	}

	if key.Compression.Enabled() && modality == "chat" && shape.Raw != nil {
		if compressed, err := compress.Apply(shape.Raw, key.Compression); err == nil {
			shape.Raw = compressed
			shape.Size = int64(len(compressed))
			body = bytes.NewReader(compressed)
		}
	}

	// A cached non-stream body cannot be replayed as SSE, so stream requests always
	// reach the provider.
	cacheable := s.responses != nil && !shape.Stream && shape.Raw != nil && cacheEligible(key, r, modality, shape)
	hash := ""
	if cacheable {
		if computed, err := responsecache.Hash(r.URL.Path, shape.Raw); err == nil {
			hash = computed
			if entry, hit, err := s.responses.Lookup(r.Context(), key.ID, hash); err == nil && hit {
				s.metrics.CacheHit()
				s.prepareDiagnostics(w, nil, 0, "hit", shape.Stream)
				if !shape.Stream {
					s.diagnosticCost(w, nil, 0, 0, false)
				}
				if s.limits != nil {
					s.limits.RecordTokens(key.ID, entry.PromptTokens+entry.CompletionTokens)
				}
				writeCached(w, entry)
				if shape.Stream {
					s.diagnosticCost(w, nil, 0, 0, true)
				}
				s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, nil, http.StatusOK, true, entry.PromptTokens, entry.CompletionTokens, entry.PromptTokens+entry.CompletionTokens, "", start)
				return
			}
			s.metrics.CacheMiss()
		}
	}

	attempts := s.attemptsFor(shape.Model, shape.Raw)
	if len(attempts) == 0 {
		s.logRejection(key, r, shape.Model, modality, shape.Stream, http.StatusNotFound, "model "+shape.Model+" not found", start)
		writeError(w, http.StatusNotFound, "model_not_found", "model "+shape.Model+" not found")
		return
	}

	delivery, tries, trail, err := s.dispatch(r, body, shape, attempts)
	if err != nil {
		status := statusForError(err)
		s.setDispatchDiagnostics(w, tries)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, nil, status, false, 0, 0, 0, withTrail(err.Error(), trail), start)
		s.writeDispatchError(w, err, status)
		return
	}
	if err := s.translateResponse(delivery, shape); err != nil {
		delivery.cancel()
		delivery.resp.Body.Close()
		s.prepareDiagnostics(w, delivery, tries, "miss", shape.Stream)
		s.diagnosticCost(w, delivery, 0, 0, false)
		s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, nil, http.StatusBadGateway, false, 0, 0, 0, err.Error(), start)
		writeError(w, http.StatusBadGateway, "translation_failed", "could not translate the upstream response")
		return
	}
	defer delivery.cancel()
	defer func() { delivery.resp.Body.Close() }()
	delivery.routeReason = s.routeReason(shape.Model, shape.Raw, delivery.model)
	s.prepareDiagnostics(w, delivery, tries, "miss", shape.Stream)

	var prompt, completion int64
	cost := func(prompt, completion int64, trailer bool) {
		prompt, completion = fillPrompt(modality, delivery.resp.StatusCode, shape.Raw, prompt, completion)
		s.diagnosticCost(w, delivery, prompt, completion, trailer)
	}
	switch {
	case hash != "" && !shape.Stream && delivery.resp.StatusCode >= 200 && delivery.resp.StatusCode < 300:
		var sub string
		prompt, completion, sub = s.writeCacheable(w, r, key.ID, hash, shape.Model, modality, delivery.resp,
			func(prompt, completion int64) { cost(prompt, completion, false) })
		delivery.subProvider = sub
	case !shape.Stream && strings.HasPrefix(delivery.resp.Header.Get("Content-Type"), "application/json"):
		var sub string
		prompt, completion, sub = s.writeMeasured(w, delivery.resp, modality,
			func(prompt, completion int64) { cost(prompt, completion, false) })
		delivery.subProvider = sub
	default:
		if shape.Stream {
			source := delivery.resp.Body
			if delivery.hideUsage {
				// The guard bytes must pass through the filter too.
				source = delivery.takeFirst()
				delivery.resp.Header.Del("Content-Length")
			}
			observed := newUsageReader(source, modality)
			observed.since = start
			observed.observe(delivery.first)
			delivery.resp.Body = observed
			if delivery.hideUsage {
				delivery.resp.Body = newUsageHider(observed)
			}
			_ = writeResponse(w, delivery.resp, delivery.first)
			prompt, completion = observed.Tokens()
			delivery.firstContent = observed.FirstContent()
			if provider := observed.Provider(); provider != "" {
				delivery.subProvider = provider
			}
			cost(prompt, completion, true)
		} else {
			// The response may already be partially written; the client is gone then.
			s.diagnosticCost(w, delivery, 0, 0, false)
			_ = writeResponse(w, delivery.resp, delivery.first)
		}
	}
	if delivery.usage != nil {
		if translatedPrompt, translatedCompletion := delivery.usage(); translatedPrompt > 0 || translatedCompletion > 0 {
			prompt, completion = translatedPrompt, translatedCompletion
		}
	}
	prompt, completion = fillPrompt(modality, delivery.resp.StatusCode, shape.Raw, prompt, completion)
	if s.limits != nil {
		s.limits.RecordTokens(key.ID, prompt+completion)
	}
	s.quotas.Record(delivery.key.ID, prompt+completion)
	s.logEvent(requestid.From(r.Context()), key, clientip.String(r.Context()), shape.Model, modality, shape.Stream, delivery, delivery.resp.StatusCode, false, prompt, completion, 0, "", start)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already on the wire, so a failed encode cannot become an
	// error response; it has to reach the log instead of disappearing.
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("router: encode json response", "error", err)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{"message": message, "type": "gorizon_error", "code": code},
	})
}

func (s *Server) writeDispatchError(w http.ResponseWriter, err error, status int) {
	var unsupported *translate.UnsupportedError
	if errors.As(err, &unsupported) {
		writeError(w, http.StatusBadRequest, "unsupported_for_provider", unsupported.Error())
		return
	}
	var open *breakerOpenError
	if errors.As(err, &open) {
		if open.wait > 0 {
			seconds := int((open.wait + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
		}
		writeError(w, http.StatusServiceUnavailable, "upstream_unavailable", "all upstream providers are temporarily unavailable")
		return
	}
	switch status {
	case http.StatusServiceUnavailable:
		writeError(w, status, "proxy_pool_exhausted", "kill switch triggered: no healthy proxy")
	case http.StatusTooManyRequests:
		if wait, ok := retryAfterDuration(err); ok {
			seconds := int((wait + time.Second - 1) / time.Second)
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
		}
		writeError(w, status, "no_upstream_key", "no upstream key available")
	case http.StatusGatewayTimeout:
		writeError(w, status, "upstream_timeout", "upstream did not answer in time")
	default:
		writeError(w, status, "upstream_unavailable", "upstream request failed")
	}
}

func statusForError(err error) int {
	var unsupported *translate.UnsupportedError
	var open *breakerOpenError
	switch {
	case errors.As(err, &unsupported):
		return http.StatusBadRequest
	case errors.As(err, &open):
		return http.StatusServiceUnavailable
	case errors.Is(err, proxy.ErrKillSwitchTriggered):
		return http.StatusServiceUnavailable
	case errors.Is(err, keypool.ErrNoKeyAvailable):
		return http.StatusTooManyRequests
	case errors.Is(err, context.Canceled):
		// The client closed the connection; do not count it as an upstream 5xx.
		return 499
	case errors.Is(err, errFirstByteTimeout), errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout
	default:
		return http.StatusBadGateway
	}
}
