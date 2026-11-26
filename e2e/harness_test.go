//go:build e2e

// Package e2e runs the real gorizon binary against a scripted upstream over
// real sockets: admin API, routing, retries, accounting, headers, currency and
// balance probes.
//
//	go test -tags e2e -count=1 -v ./e2e
//
// GORIZON_E2E_BIN reuses a prebuilt binary instead of running go build.
// GORIZON_E2E_REAL_* variables add a run against a real provider; see
// real_test.go.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	adminPassword = "e2e-admin-password"
	masterKey     = "abababababababababababababababababababababababababababababababab"
)

var (
	gz *instance
	up *upstream
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	bin, err := binary()
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: build gorizon:", err)
		return 1
	}
	up = newUpstream()
	defer up.Close()
	gz, err = start(bin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "e2e: start gorizon:", err)
		return 1
	}
	code := m.Run()
	gz.stop()
	if code != 0 {
		gz.dumpLog()
	}
	gz.cleanup()
	return code
}

// binary builds into the user cache so the path stays stable between runs;
// Windows then remembers the firewall decision for the listening executable.
func binary() (string, error) {
	if bin := strings.TrimSpace(os.Getenv("GORIZON_E2E_BIN")); bin != "" {
		return bin, nil
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "gorizon-e2e")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "gorizon")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, "./cmd/gorizon")
	cmd.Dir = ".."
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out, nil
}

type instance struct {
	cmd     *exec.Cmd
	base    string
	dataDir string
	logPath string
	exited  chan struct{}
}

func freePort() (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer listener.Close()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	return port, err
}

func start(bin string) (*instance, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	dataDir, err := os.MkdirTemp("", "gorizon-e2e-*")
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join(dataDir, "gorizon.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}

	env := []string{}
	for _, item := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(item), "GORIZON_") {
			env = append(env, item)
		}
	}
	env = append(env,
		"GORIZON_DATA_DIR="+filepath.Join(dataDir, "data"),
		"GORIZON_PORT="+port,
		"GORIZON_MASTER_KEY="+masterKey,
		"GORIZON_ADMIN_PASSWORD="+adminPassword,
		"GORIZON_TRUSTED_PROXIES=127.0.0.1/32,::1/128",
		"GORIZON_BREAKER_FAILURES=1000",
		"GORIZON_MAX_INFLIGHT_BODY_MB=8",
	)

	cmd := exec.Command(bin, "serve")
	cmd.Env = env
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return nil, err
	}
	inst := &instance{
		cmd:     cmd,
		base:    "http://127.0.0.1:" + port,
		dataDir: dataDir,
		logPath: logPath,
		exited:  make(chan struct{}),
	}
	go func() {
		_ = cmd.Wait()
		logFile.Close()
		close(inst.exited)
	}()

	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-inst.exited:
			inst.dumpLog()
			return nil, errors.New("gorizon exited during startup")
		default:
		}
		resp, err := http.Get(inst.base + "/healthz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return inst, nil
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	inst.stop()
	inst.dumpLog()
	return nil, errors.New("gorizon did not become healthy in 30s")
}

func (i *instance) stop() {
	if i == nil || i.cmd.Process == nil {
		return
	}
	select {
	case <-i.exited:
		return
	default:
	}
	_ = i.cmd.Process.Kill()
	select {
	case <-i.exited:
	case <-time.After(10 * time.Second):
	}
}

func (i *instance) cleanup() {
	if i != nil {
		_ = os.RemoveAll(i.dataDir)
	}
}

func (i *instance) dumpLog() {
	data, err := os.ReadFile(i.logPath)
	if err != nil {
		return
	}
	if len(data) > 32<<10 {
		data = data[len(data)-32<<10:]
	}
	fmt.Fprintf(os.Stderr, "---- gorizon log tail ----\n%s\n--------------------------\n", data)
}

// admin is a logged-in admin session.
type admin struct {
	client *http.Client
	base   string
}

func newAdmin(t *testing.T, password string) *admin {
	t.Helper()
	a, status, err := tryAdmin(password)
	if err != nil {
		t.Fatalf("admin login: %v", err)
	}
	if status != http.StatusOK {
		t.Fatalf("admin login status = %d", status)
	}
	return a
}

func tryAdmin(password string) (*admin, int, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, 0, err
	}
	a := &admin{client: &http.Client{Jar: jar, Timeout: 30 * time.Second}, base: gz.base}
	status, _, _ := a.raw(http.MethodPost, "/admin/login", map[string]string{"password": password}, nil)
	return a, status, nil
}

func (a *admin) raw(method, path string, body any, header http.Header) (int, []byte, http.Header) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, a.base+path, reader)
	if err != nil {
		panic(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, []byte(err.Error()), nil
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, data, resp.Header
}

// call asserts the status and decodes the body into out when out is not nil.
func (a *admin) call(t *testing.T, method, path string, body any, want int, out any) {
	t.Helper()
	status, data, _ := a.raw(method, path, body, nil)
	if status != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, status, want, truncate(data))
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			t.Fatalf("%s %s: decode %s: %v", method, path, truncate(data), err)
		}
	}
}

func truncate(data []byte) string {
	if len(data) > 600 {
		return string(data[:600]) + "..."
	}
	return string(data)
}

type created struct {
	ID int64 `json:"id"`
}

type providerSpec struct {
	Name          string
	Protocol      string
	BaseURL       string
	PriceCurrency string
	Keys          []string
	Models        []modelSpec
	Responses     bool
	BalanceProbe  any
}

type modelSpec struct {
	ID       string
	Alias    string
	Modality string
	In, Out  float64
	Currency string
}

type provider struct {
	ID     int64
	KeyIDs []int64
}

func (a *admin) provider(t *testing.T, spec providerSpec) provider {
	t.Helper()
	protocol := spec.Protocol
	if protocol == "" {
		protocol = "openai"
	}
	base := spec.BaseURL
	if base == "" {
		base = up.URL() + "/v1"
	}
	body := map[string]any{
		"name": spec.Name, "type": protocol, "base_url": base,
		"api_protocol": protocol, "enabled": true, "key_rotation": "round_robin",
		"auto_sync_models": false, "price_currency": spec.PriceCurrency,
		"supports_responses": spec.Responses,
	}
	if spec.BalanceProbe != nil {
		body["balance_probe"] = spec.BalanceProbe
	}
	var p created
	a.call(t, http.MethodPost, "/admin/providers", body, http.StatusCreated, &p)
	out := provider{ID: p.ID}
	for i, secret := range spec.Keys {
		var k created
		a.call(t, http.MethodPost, fmt.Sprintf("/admin/providers/%d/keys", p.ID),
			map[string]any{"name": fmt.Sprintf("%s-%d", spec.Name, i), "api_key": secret, "weight": 1},
			http.StatusCreated, &k)
		out.KeyIDs = append(out.KeyIDs, k.ID)
	}
	for _, m := range spec.Models {
		modality := m.Modality
		if modality == "" {
			modality = "chat"
		}
		alias := m.Alias
		if alias == "" {
			alias = m.ID
		}
		a.call(t, http.MethodPost, fmt.Sprintf("/admin/providers/%d/models", p.ID), map[string]any{
			"model_id": m.ID, "alias": alias, "modality": modality,
			"input_price": m.In, "output_price": m.Out, "currency": m.Currency, "enabled": true,
		}, http.StatusCreated, nil)
	}
	return out
}

type issued struct {
	ID  int64  `json:"id"`
	Key string `json:"key"`
}

func (a *admin) clientKey(t *testing.T, body map[string]any) issued {
	t.Helper()
	if _, ok := body["active"]; !ok {
		body["active"] = true
	}
	var key issued
	a.call(t, http.MethodPost, "/admin/client-keys", body, http.StatusCreated, &key)
	if key.Key == "" {
		t.Fatal("client key response has no key")
	}
	return key
}

type logEvent struct {
	RequestID        string
	ModelRequested   string
	ProviderKeyID    int64
	StatusCode       int
	PromptTokens     int64
	CompletionTokens int64
	Cost             float64
	ClientIP         string
	Modality         string
}

// waitLog polls until the batched request log has the request.
func (a *admin) waitLog(t *testing.T, requestID string) logEvent {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var page struct {
			Data []logEvent `json:"data"`
		}
		a.call(t, http.MethodGet, "/admin/logs?request_id="+requestID, nil, http.StatusOK, &page)
		if len(page.Data) > 0 {
			return page.Data[0]
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("request %s did not reach the log within 10s", requestID)
	return logEvent{}
}

type apiCall struct {
	Path    string
	Key     string
	Body    any
	Raw     []byte
	Type    string
	Header  http.Header
	Timeout time.Duration
}

type apiResult struct {
	Status int
	Body   []byte
	Header http.Header
	ID     string
}

func api(t *testing.T, c apiCall) apiResult {
	t.Helper()
	payload := c.Raw
	if payload == nil && c.Body != nil {
		data, err := json.Marshal(c.Body)
		if err != nil {
			t.Fatal(err)
		}
		payload = data
	}
	timeout := c.Timeout
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, gz.base+c.Path, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	contentType := c.Type
	if contentType == "" {
		contentType = "application/json"
	}
	req.Header.Set("Content-Type", contentType)
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	for name, values := range c.Header {
		req.Header.Del(name)
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", c.Path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("POST %s: read body: %v", c.Path, err)
	}
	return apiResult{Status: resp.StatusCode, Body: data, Header: resp.Header, ID: resp.Header.Get("X-Request-Id")}
}

func chatBody(model string, stream bool) map[string]any {
	return map[string]any{
		"model":    model,
		"stream":   stream,
		"messages": []map[string]string{{"role": "user", "content": "hello"}},
	}
}

func expectStatus(t *testing.T, r apiResult, want int) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status = %d, want %d: %s", r.Status, want, truncate(r.Body))
	}
}
