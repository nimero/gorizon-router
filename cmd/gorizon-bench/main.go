// Command gorizon-bench measures Gorizon overhead against a local mock
// upstream. It is a developer tool and is not part of release artifacts.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gorizon-router/internal/cache"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/keypool"
	"gorizon-router/internal/proxy"
	"gorizon-router/internal/quota"
	"gorizon-router/internal/router"
)

const clientKey = "sk-grzn-bench"

type config struct {
	scenario    string
	concurrency int
	duration    time.Duration
	ttft        time.Duration
	chunks      int
	chunkDelay  time.Duration
	asJSON      bool
}

func main() {
	cfg := config{}
	flag.StringVar(&cfg.scenario, "scenario", "all", "nonstream, sse, translate or all")
	flag.IntVar(&cfg.concurrency, "concurrency", 0, "parallel requests (scenario default when 0)")
	flag.DurationVar(&cfg.duration, "duration", 5*time.Second, "measurement duration")
	flag.DurationVar(&cfg.ttft, "ttft", 20*time.Millisecond, "mock time to first byte")
	flag.IntVar(&cfg.chunks, "chunks", 100, "SSE chunks")
	flag.DurationVar(&cfg.chunkDelay, "chunk-delay", 20*time.Millisecond, "delay between SSE chunks")
	flag.BoolVar(&cfg.asJSON, "json", false, "print json")
	flag.Parse()

	scenarios := []string{cfg.scenario}
	if cfg.scenario == "all" {
		scenarios = []string{"nonstream", "sse", "translate"}
	}
	results := make([]scenarioResult, 0, len(scenarios))
	for _, scenario := range scenarios {
		result, err := runScenario(scenario, cfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		results = append(results, result)
	}
	if cfg.asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(results)
		return
	}
	printTable(results)
}

type scenarioResult struct {
	Scenario    string     `json:"scenario"`
	Concurrency int        `json:"concurrency"`
	Duration    string     `json:"duration"`
	Direct      loadResult `json:"direct"`
	Proxy       loadResult `json:"proxy"`
	AddedP50Ms  float64    `json:"added_p50_ms"`
	AddedP95Ms  float64    `json:"added_p95_ms"`
	AddedP99Ms  float64    `json:"added_p99_ms"`
}

type loadResult struct {
	Requests    int64   `json:"requests"`
	RPS         float64 `json:"rps"`
	P50Ms       float64 `json:"p50_ms"`
	P95Ms       float64 `json:"p95_ms"`
	P99Ms       float64 `json:"p99_ms"`
	PeakRSSByte int64   `json:"peak_rss_bytes"`
	Goroutines  int     `json:"goroutines_peak"`
}

func runScenario(name string, cfg config) (scenarioResult, error) {
	concurrency := cfg.concurrency
	if concurrency <= 0 {
		if name == "nonstream" {
			concurrency = 200
		} else {
			concurrency = 1000
		}
	}
	mock := newMock(cfg)
	defer mock.Close()

	providerProtocol := domain.ProtocolOpenAI
	if name == "translate" {
		providerProtocol = domain.ProtocolAnthropic
	}
	gorizon := startGorizon(mock.URL, providerProtocol)
	defer gorizon.Close()

	openAIBody := []byte(`{"model":"bench-model","stream":` + fmt.Sprint(name != "nonstream") + `,"max_tokens":128,"messages":[{"role":"user","content":"hello"}]}`)
	directURL := mock.URL + "/v1/chat/completions"
	directBody := openAIBody
	directHeaders := map[string]string{"Content-Type": "application/json"}
	if name == "translate" {
		anthropicBody, err := translatorBody(openAIBody)
		if err != nil {
			return scenarioResult{}, err
		}
		directURL = mock.URL + "/v1/messages"
		directBody = anthropicBody
		directHeaders["anthropic-version"] = "2023-06-01"
	}
	proxyHeaders := map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + clientKey,
	}

	direct := runLoad(directURL, directBody, directHeaders, concurrency, cfg.duration)
	proxied := runLoad(gorizon.URL+"/v1/chat/completions", openAIBody, proxyHeaders, concurrency, cfg.duration)
	return scenarioResult{
		Scenario:    name,
		Concurrency: concurrency,
		Duration:    cfg.duration.String(),
		Direct:      direct,
		Proxy:       proxied,
		AddedP50Ms:  proxied.P50Ms - direct.P50Ms,
		AddedP95Ms:  proxied.P95Ms - direct.P95Ms,
		AddedP99Ms:  proxied.P99Ms - direct.P99Ms,
	}, nil
}

func translatorBody(openAI []byte) ([]byte, error) {
	// The benchmark binary only needs a minimal Anthropic body; keeping this
	// local avoids importing the translator just to build a request.
	var payload struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(openAI, &payload); err != nil {
		return nil, err
	}
	out := map[string]any{
		"model":      payload.Model,
		"max_tokens": 128,
		"stream":     true,
		"messages": []any{map[string]any{
			"role":    "user",
			"content": payload.Messages[0].Content,
		}},
	}
	return json.Marshal(out)
}

func startGorizon(baseURL string, protocol domain.APIProtocol) *httptest.Server {
	provider := domain.Provider{
		ID: 1, Name: "bench", Type: string(protocol), BaseURL: baseURL,
		KeyRotation: domain.RotationRoundRobin, APIProtocol: protocol,
	}
	model := domain.Model{
		ID: 1, ProviderID: 1, ModelID: "bench-model", Modality: domain.ModalityChat,
		InputPrice: 1, OutputPrice: 2, Currency: "USD",
	}
	upstreamKey := domain.ProviderKey{
		ID: 1, ProviderID: 1, Name: "bench-key", APIKey: domain.Secret("upstream-key"),
		Status: domain.KeyActive, Weight: 1,
	}
	sum := sha256.Sum256([]byte(clientKey))
	client := domain.ClientKey{ID: 1, Name: "bench", KeyHash: hex.EncodeToString(sum[:])}
	hot := cache.New()
	hot.Replace(cache.NewSnapshot(
		[]domain.Model{model}, []domain.ClientKey{client},
		[]domain.ProviderKey{upstreamKey}, []domain.Provider{provider}, nil,
	))
	keys := keypool.NewRegistry(time.Now)
	keys.Sync([]domain.Provider{provider}, []domain.ProviderKey{upstreamKey})
	quotas := quota.NewRegistry(time.Now)
	quotas.Sync([]domain.ProviderKey{upstreamKey})
	handler := router.New(router.Deps{
		Cache: hot, Keys: keys, Quotas: quotas,
		Proxies: proxy.NewState(nil), Now: time.Now,
	})
	return httptest.NewServer(handler)
}

type mock struct {
	*httptest.Server
	cfg config
}

func newMock(cfg config) *mock {
	m := &mock{cfg: cfg}
	m.Server = httptest.NewServer(http.HandlerFunc(m.handle))
	return m
}

func (m *mock) handle(w http.ResponseWriter, r *http.Request) {
	stream := strings.Contains(r.Header.Get("Content-Type"), "event-stream")
	if r.URL.Path == "/v1/chat/completions" {
		var payload struct {
			Stream bool `json:"stream"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &payload)
		stream = payload.Stream
	} else {
		var payload struct {
			Stream bool `json:"stream"`
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &payload)
		stream = payload.Stream
	}
	time.Sleep(m.cfg.ttft)
	if r.URL.Path == "/v1/messages" {
		m.anthropicStream(w)
		return
	}
	if !stream {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"bench","object":"chat.completion","model":"bench-model","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	if flusher != nil {
		flusher.Flush()
	}
	for i := 0; i < m.cfg.chunks; i++ {
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"x"},"finish_reason":null}]}`+"\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		if m.cfg.chunkDelay > 0 {
			time.Sleep(m.cfg.chunkDelay)
		}
	}
	io.WriteString(w, `data: {"choices":[{"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":`+fmt.Sprint(m.cfg.chunks)+`}}`+"\n\n")
	io.WriteString(w, "data: [DONE]\n\n")
}

func (m *mock) anthropicStream(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
	flusher, _ := w.(http.Flusher)
	io.WriteString(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_bench\",\"usage\":{\"input_tokens\":1}}}\n\n")
	io.WriteString(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
	if flusher != nil {
		flusher.Flush()
	}
	for i := 0; i < m.cfg.chunks; i++ {
		io.WriteString(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"x\"}}\n\n")
		if flusher != nil {
			flusher.Flush()
		}
		if m.cfg.chunkDelay > 0 {
			time.Sleep(m.cfg.chunkDelay)
		}
	}
	io.WriteString(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":100}}\n\n")
	io.WriteString(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
}

func runLoad(url string, body []byte, headers map[string]string, concurrency int, duration time.Duration) loadResult {
	client := &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        concurrency * 2,
			MaxIdleConnsPerHost: concurrency * 2,
			MaxConnsPerHost:     concurrency * 2,
		},
		Timeout: 2 * time.Minute,
	}
	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()
	var (
		mu        sync.Mutex
		latencies []time.Duration
		requests  atomic.Int64
		peakG     atomic.Int64
		peakRSS   atomic.Int64
		wg        sync.WaitGroup
	)
	start := time.Now()
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
				if err != nil {
					return
				}
				for name, value := range headers {
					request.Header.Set(name, value)
				}
				started := time.Now()
				response, err := client.Do(request)
				if err != nil {
					return
				}
				_, _ = io.Copy(io.Discard, response.Body)
				response.Body.Close()
				elapsed := time.Since(started)
				requests.Add(1)
				mu.Lock()
				latencies = append(latencies, elapsed)
				mu.Unlock()
			}
		}()
	}
	samplerDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-samplerDone:
				return
			case <-ticker.C:
				if value := int64(runtime.NumGoroutine()); value > peakG.Load() {
					peakG.Store(value)
				}
				if value := currentRSS(); value > peakRSS.Load() {
					peakRSS.Store(value)
				}
			}
		}
	}()
	wg.Wait()
	close(samplerDone)
	elapsed := time.Since(start)
	mu.Lock()
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	samples := append([]time.Duration(nil), latencies...)
	mu.Unlock()
	return loadResult{
		Requests:    requests.Load(),
		RPS:         float64(requests.Load()) / elapsed.Seconds(),
		P50Ms:       percentileMs(samples, 50),
		P95Ms:       percentileMs(samples, 95),
		P99Ms:       percentileMs(samples, 99),
		PeakRSSByte: peakRSS.Load(),
		Goroutines:  int(peakG.Load()),
	}
}

func percentileMs(samples []time.Duration, percentile int) float64 {
	if len(samples) == 0 {
		return 0
	}
	index := (len(samples) - 1) * percentile / 100
	return float64(samples[index].Microseconds()) / 1000
}

func currentRSS() int64 {
	data, err := os.ReadFile("/proc/self/status")
	if err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "VmHWM:") {
				fields := strings.Fields(line)
				if len(fields) >= 2 {
					var kb int64
					fmt.Sscan(fields[1], &kb)
					return kb * 1024
				}
			}
		}
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return int64(mem.Sys)
}

func printTable(results []scenarioResult) {
	fmt.Println("| scenario | concurrency | direct p50/p95/p99 ms | gorizon p50/p95/p99 ms | added p50/p95/p99 ms | rps | peak RSS | goroutines |")
	fmt.Println("|---|---|---|---|---|---|---|---|")
	for _, result := range results {
		fmt.Printf("| %s | %d | %.1f / %.1f / %.1f | %.1f / %.1f / %.1f | %.1f / %.1f / %.1f | %.0f | %.1f MB | %d |\n",
			result.Scenario, result.Concurrency,
			result.Direct.P50Ms, result.Direct.P95Ms, result.Direct.P99Ms,
			result.Proxy.P50Ms, result.Proxy.P95Ms, result.Proxy.P99Ms,
			result.AddedP50Ms, result.AddedP95Ms, result.AddedP99Ms,
			result.Proxy.RPS, float64(result.Proxy.PeakRSSByte)/(1<<20), result.Proxy.Goroutines)
	}
}
