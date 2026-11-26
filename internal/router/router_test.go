package router_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/breaker"
	"gorizon-router/internal/budget"
	"gorizon-router/internal/cache"
	"gorizon-router/internal/clientip"
	"gorizon-router/internal/currency"
	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/livetail"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/ratelimit"
	"gorizon-router/internal/requestlog"
	"gorizon-router/internal/responsecache"
	"gorizon-router/internal/router"
	"gorizon-router/internal/videotask"
)

const testClientKey = "sk-grzn-test"

func hashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type fixtureOpts struct {
	providers          []domain.Provider
	models             []domain.Model
	keys               []domain.ProviderKey
	combos             []domain.Combo
	client             domain.ClientKey
	clients            []domain.ClientKey
	proxies            *proxy.State
	firstByte          time.Duration
	upstreamTimeout    time.Duration
	headerTimeout      time.Duration
	streamIdle         time.Duration
	probeTimeout       time.Duration
	responses          *responsecache.Cache
	limits             *ratelimit.Registry
	budget             *budget.Ledger
	logs               *requestlog.Writer
	money              *currency.Converter
	video              *videotask.Store
	routes             *customroute.Registry
	live               *livetail.Hub
	admin              *adminauth.Auth
	breaker            *breaker.Breaker
	upstream           *http.Client
	cookieSecure       bool
	customBody         int64
	maxInflightBody    int64
	clientIP           *clientip.Resolver
	trustedOrigins     []string
	corsOrigins        []string
	db                 *sql.DB
	currencySync       router.CurrencySyncer
	metricsToken       string
	disableDiagnostics bool
}

type fixture struct {
	handler   http.Handler
	keys      *keypool.Registry
	quotas    *quota.Registry
	client    domain.ClientKey
	db        *sql.DB
	responses *responsecache.Cache
	breaker   *breaker.Breaker
}

func newFixture(o fixtureOpts) *fixture {
	if o.proxies == nil {
		o.proxies = proxy.NewState(nil)
	}
	if o.client.KeyHash == "" {
		o.client = domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey)}
	}
	clients := o.clients
	if len(clients) == 0 {
		clients = []domain.ClientKey{o.client}
	}
	c := cache.New()
	c.Replace(cache.NewSnapshot(o.models, clients, o.keys, o.providers, o.combos))

	keys := keypool.NewRegistry(time.Now)
	keys.Sync(o.providers, o.keys)
	quotas := quota.NewRegistry(time.Now)
	quotas.Sync(o.keys)
	if o.limits != nil {
		o.limits.Sync(clients)
	}
	if o.budget == nil {
		o.budget = budget.New(time.Now)
		o.budget.Sync(clients)
	}

	server := router.New(router.Deps{
		Cache:                 c,
		Keys:                  keys,
		Quotas:                quotas,
		Proxies:               o.proxies,
		FirstByteTimeout:      o.firstByte,
		UpstreamTimeout:       o.upstreamTimeout,
		UpstreamHeaderTimeout: o.headerTimeout,
		StreamIdleTimeout:     o.streamIdle,
		ProbeTimeout:          o.probeTimeout,
		CustomBodyLimit:       o.customBody,
		MaxInflightBodyBytes:  o.maxInflightBody,
		Responses:             o.responses,
		Limits:                o.limits,
		Budget:                o.budget,
		Logs:                  o.logs,
		Money:                 o.money,
		Video:                 o.video,
		Routes:                o.routes,
		Live:                  o.live,
		Admin:                 o.admin,
		Breaker:               o.breaker,
		MetricsToken:          o.metricsToken,
		DisableDiagnostics:    o.disableDiagnostics,
		Client:                o.upstream,
		CookieSecure:          o.cookieSecure,
		ClientIP:              o.clientIP,
		TrustedOrigins:        o.trustedOrigins,
		CORSOrigins:           o.corsOrigins,
		DB:                    o.db,
	})
	if o.currencySync != nil {
		server.SetCurrencySync(o.currencySync)
	}
	return &fixture{
		handler:   server,
		keys:      keys,
		quotas:    quotas,
		client:    o.client,
		db:        o.db,
		responses: o.responses,
		breaker:   o.breaker,
	}
}

func (f *fixture) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(f.handler)
	t.Cleanup(srv.Close)
	return srv
}

func (f *fixture) request(t *testing.T, method, url string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	return f.requestWithKey(t, testClientKey, method, url, body, contentType)
}

func (f *fixture) requestWithKey(t *testing.T, rawKey, method, url string, body io.Reader, contentType string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+rawKey)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func provider(id int64, typ, baseURL string) domain.Provider {
	return domain.Provider{ID: id, Name: fmt.Sprintf("p%d", id), Type: typ, BaseURL: baseURL, KeyRotation: domain.RotationRoundRobin}
}

func model(id, providerID int64, publicID string, price float64) domain.Model {
	return domain.Model{
		ID: id, ProviderID: providerID, ModelID: publicID,
		Modality: domain.ModalityChat, InputPrice: price, OutputPrice: price,
	}
}

func key(id, providerID int64, secret string) domain.ProviderKey {
	return domain.ProviderKey{ID: id, ProviderID: providerID, Name: fmt.Sprintf("k%d", id), APIKey: domain.Secret(secret), Weight: 1, Status: domain.KeyActive}
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(body)
}

func newCountingUpstream(t *testing.T, calls *atomic.Int64) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"resp-1","usage":{"prompt_tokens":3,"completion_tokens":4}}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func newAuthedRequest(method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+testClientKey)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func TestModelsEndpointRequiresAValidKey(t *testing.T) {
	f := newFixture(fixtureOpts{})
	srv := f.server(t)

	resp, err := http.Get(srv.URL + "/v1/models")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/v1/models", nil)
	req.Header.Set("Authorization", "Bearer sk-grzn-wrong")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("unknown key status = %d, want 401", resp.StatusCode)
	}
}

func TestModelsEndpointFiltersByACLAndListsCombos(t *testing.T) {
	base := fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://upstream")},
		models:    []domain.Model{model(1, 1, "model-a", 1), model(2, 1, "model-b", 1)},
		combos:    []domain.Combo{{ID: 1, Name: "smart", Strategy: domain.ComboFallback, Targets: []domain.ComboTarget{{Model: "model-a", Weight: 1}}}},
	}

	gated := base
	gated.client = domain.ClientKey{ID: 2, Name: "gated", KeyHash: hashKey(testClientKey), AllowedModels: []string{"model-a"}}
	f := newFixture(gated)
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	var body struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Data) != 1 || body.Data[0].ID != "model-a" {
		t.Errorf("gated models = %v, want only model-a", body.Data)
	}

	open := newFixture(base)
	srv = open.server(t)
	resp = open.request(t, http.MethodGet, srv.URL+"/v1/models", nil, "")
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var ids []string
	for _, m := range body.Data {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "model-a,model-b,smart" {
		t.Errorf("open models = %v, want all models and the combo", ids)
	}
}

func TestInflightBodyBudgetReturns503(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers:       []domain.Provider{provider(1, "openai", "https://unused")},
		models:          []domain.Model{model(1, 1, "chat-model", 1)},
		keys:            []domain.ProviderKey{key(1, 1, "upstream-key")},
		maxInflightBody: 64 << 10,
	})
	srv := f.server(t)

	large := `{"model":"chat-model","messages":[{"role":"user","content":"` + strings.Repeat("x", 200<<10) + `"}]}`
	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(large), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1", got)
	}
}

func TestCustomPassthroughSkipsAQuotaExhaustedKey(t *testing.T) {
	var gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/echo", ProviderID: 1}})
	exhausted := key(1, 1, "exhausted-key")
	exhausted.Quota = domain.QuotaRule{Requests: 1, Window: time.Hour}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{exhausted, key(2, 1, "healthy-key")},
		routes:    routes,
	})
	f.quotas.Record(1, 0)
	srv := f.server(t)

	resp := f.request(t, http.MethodGet, srv.URL+"/custom/echo/v1/models", nil, "")
	body := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body = %s", resp.StatusCode, body)
	}
	if gotAuth != "Bearer healthy-key" {
		t.Errorf("Authorization = %q, want the healthy key", gotAuth)
	}
}

func TestEachProviderKeyIsTriedOnceAndRetryAfterIsReported(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen[r.Header.Get("Authorization")]++
		mu.Unlock()
		w.Header().Set("Retry-After", "7")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "first-key"), key(2, 1, "second-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got != "7" {
		t.Errorf("Retry-After = %q, want 7", got)
	}
	mu.Lock()
	defer mu.Unlock()
	for key, count := range seen {
		if count != 1 {
			t.Errorf("key %s was tried %d times, want 1", key, count)
		}
	}
	if len(seen) != 2 {
		t.Errorf("keys tried = %d, want 2", len(seen))
	}
}

func TestRetryAfterIgnoresQuotaExhaustedAvailableKey(t *testing.T) {
	var calls atomic.Int64
	exhausted := key(1, 1, "exhausted-key")
	exhausted.Quota = domain.QuotaRule{Requests: 1, Window: time.Hour}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", newCountingUpstream(t, &calls))},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{exhausted, key(2, 1, "cooling-key")},
	})
	f.quotas.Record(1, 0)
	f.keys.Report(1, 2, http.StatusTooManyRequests, http.Header{"Retry-After": []string{"7"}})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
	readBody(t, resp)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
	if got := resp.Header.Get("Retry-After"); got != "7" {
		t.Errorf("Retry-After = %q, want the cooling key's 7 seconds", got)
	}
	if calls.Load() != 0 {
		t.Errorf("upstream calls = %d, want none", calls.Load())
	}
}

func TestLargeJSONResponseIsStreamedWhole(t *testing.T) {
	payload := `{"data":"` + strings.Repeat("x", 12<<20) + `"}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, payload)
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	for _, cache := range []bool{false, true} {
		req, _ := newAuthedRequest("POST", srv.URL+"/v1/chat/completions",
			strings.NewReader(`{"model":"chat-model","messages":[]}`))
		if cache {
			req.Header.Set("X-Gorizon-Cache", "true")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request: %v", err)
		}
		body := readBody(t, resp)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("cache=%v status = %d, want 200", cache, resp.StatusCode)
		}
		if len(body) != len(payload) {
			t.Errorf("cache=%v body = %d bytes, want %d", cache, len(body), len(payload))
		}
	}
}

func TestMultipartRetryKeepsTheBodyReadable(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		attempt := len(bodies)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if attempt == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error":"slow down"}`))
			return
		}
		w.Write([]byte(`{"text":"hello"}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "whisper-1", 0)},
		keys:      []domain.ProviderKey{key(1, 1, "first-key"), key(2, 1, "second-key")},
	})
	srv := f.server(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	writer.WriteField("model", "whisper-1")
	file, _ := writer.CreateFormFile("file", "audio.mp3")
	file.Write([]byte("fake audio"))
	writer.Close()

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/audio/transcriptions", &form, writer.FormDataContentType())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", resp.StatusCode, readBody(t, resp))
	}
	readBody(t, resp)

	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 2 {
		t.Fatalf("upstream attempts = %d, want 2", len(bodies))
	}
	if bodies[0] != bodies[1] {
		t.Errorf("retry body differs from the first attempt")
	}
	if !strings.Contains(bodies[1], "fake audio") || !strings.Contains(bodies[1], "whisper-1") {
		t.Errorf("retry body = %q", bodies[1])
	}
}

func TestMultipartUploadIsSpooledAndRouted(t *testing.T) {
	var gotModel string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			t.Errorf("upstream multipart: %v", err)
			return
		}
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			if part.FormName() == "model" {
				v, _ := io.ReadAll(part)
				gotModel = string(v)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"text":"hello"}`))
	}))
	defer upstream.Close()

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "whisper-1", 0)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	writer.WriteField("model", "whisper-1")
	file, _ := writer.CreateFormFile("file", "audio.mp3")
	file.Write([]byte("fake audio"))
	writer.Close()

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/audio/transcriptions", &form, writer.FormDataContentType())
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", resp.StatusCode, readBody(t, resp))
	}
	if gotModel != "whisper-1" {
		t.Errorf("upstream model = %q, want whisper-1", gotModel)
	}
}

func TestUnknownModelAndACLAreRejected(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://upstream")},
		models:    []domain.Model{model(1, 1, "model-a", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	srv := f.server(t)

	resp := f.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"missing"}`), "application/json")
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown model status = %d, want 404", resp.StatusCode)
	}

	gated := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://upstream")},
		models:    []domain.Model{model(1, 1, "model-a", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		client:    domain.ClientKey{ID: 2, Name: "gated", KeyHash: hashKey(testClientKey), AllowedModels: []string{"other"}},
	})
	srv = gated.server(t)
	resp = gated.request(t, http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(`{"model":"model-a"}`), "application/json")
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("ACL status = %d, want 403", resp.StatusCode)
	}
}
