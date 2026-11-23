// Package metrics keeps process counters and histograms for the Prometheus
// text exposition format. The hot path uses atomic counters behind a read
// lock; rendering happens only on scrape.
package metrics

import (
	"fmt"
	"io"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var durationBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120}

const (
	modalityChat = iota
	modalityEmbedding
	modalityTTS
	modalitySTT
	modalityImage
	modalityVideo
	modalityRerank
	modalityOther
	modalityCount
)

var modalityNames = [modalityCount]string{"chat", "embedding", "tts", "stt", "image", "video", "rerank", "other"}

func modalityIndex(value string) uint8 {
	switch value {
	case "chat":
		return modalityChat
	case "embedding":
		return modalityEmbedding
	case "tts":
		return modalityTTS
	case "stt":
		return modalitySTT
	case "image":
		return modalityImage
	case "video":
		return modalityVideo
	case "rerank":
		return modalityRerank
	default:
		return modalityOther
	}
}

// StatusClass maps an HTTP status to a fixed label value.
func StatusClass(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 300 && status < 400:
		return "3xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500:
		return "5xx"
	default:
		return "other"
	}
}

func statusIndex(status int) uint8 {
	switch StatusClass(status) {
	case "2xx":
		return 0
	case "3xx":
		return 1
	case "4xx":
		return 2
	case "5xx":
		return 3
	default:
		return 4
	}
}

var statusNames = [...]string{"2xx", "3xx", "4xx", "5xx", "other"}

type requestKey struct {
	provider int64
	modality uint8
	status   uint8
}

type tokenKey struct {
	provider  int64
	direction uint8
}

type errorKey struct {
	provider int64
	reason   uint8
}

var errorReasons = []string{"timeout", "connect", "5xx", "429", "401", "killswitch"}

func errorIndex(reason string) uint8 {
	for i, value := range errorReasons {
		if value == reason {
			return uint8(i)
		}
	}
	return 0
}

type histogram struct {
	buckets []atomic.Int64
	count   atomic.Int64
	sum     atomic.Int64 // microseconds
}

func newHistogram() *histogram {
	return &histogram{buckets: make([]atomic.Int64, len(durationBuckets))}
}

func (h *histogram) observe(seconds float64) {
	for i, bound := range durationBuckets {
		if seconds <= bound {
			h.buckets[i].Add(1)
			break
		}
	}
	h.count.Add(1)
	h.sum.Add(int64(seconds * 1e6))
}

// Registry is the process-wide metric store.
type Registry struct {
	mu       sync.RWMutex
	requests map[requestKey]*atomic.Int64
	duration map[int64]*histogram
	ttft     map[int64]*histogram
	tokens   map[tokenKey]*atomic.Int64
	cost     map[int64]*atomic.Int64
	upstream map[errorKey]*atomic.Int64

	cacheHits   atomic.Int64
	cacheMisses atomic.Int64
	inflight    atomic.Int64
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{
		requests: map[requestKey]*atomic.Int64{},
		duration: map[int64]*histogram{},
		ttft:     map[int64]*histogram{},
		tokens:   map[tokenKey]*atomic.Int64{},
		cost:     map[int64]*atomic.Int64{},
		upstream: map[errorKey]*atomic.Int64{},
	}
}

func (r *Registry) counterFor(key requestKey) *atomic.Int64 {
	r.mu.RLock()
	counter := r.requests[key]
	r.mu.RUnlock()
	if counter != nil {
		return counter
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if counter = r.requests[key]; counter == nil {
		counter = &atomic.Int64{}
		r.requests[key] = counter
	}
	return counter
}

func (r *Registry) histogramFor(target map[int64]*histogram, providerID int64) *histogram {
	r.mu.RLock()
	h := target[providerID]
	r.mu.RUnlock()
	if h != nil {
		return h
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if h = target[providerID]; h == nil {
		h = newHistogram()
		target[providerID] = h
	}
	return h
}

// ObserveRequest records one finished request. providerID 0 means the request
// failed before an upstream was chosen.
func (r *Registry) ObserveRequest(providerID int64, modality string, status int, duration, ttft time.Duration, prompt, completion int64, cost float64) {
	if r == nil {
		return
	}
	r.counterFor(requestKey{provider: providerID, modality: modalityIndex(modality), status: statusIndex(status)}).Add(1)
	r.histogramFor(r.duration, providerID).observe(duration.Seconds())
	if ttft > 0 {
		r.histogramFor(r.ttft, providerID).observe(ttft.Seconds())
	}
	if prompt > 0 {
		r.tokenCounter(tokenKey{provider: providerID, direction: 0}).Add(prompt)
	}
	if completion > 0 {
		r.tokenCounter(tokenKey{provider: providerID, direction: 1}).Add(completion)
	}
	if cost > 0 {
		r.costCounter(providerID).Add(int64(cost * 1e6))
	}
}

func (r *Registry) tokenCounter(key tokenKey) *atomic.Int64 {
	r.mu.RLock()
	counter := r.tokens[key]
	r.mu.RUnlock()
	if counter != nil {
		return counter
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if counter = r.tokens[key]; counter == nil {
		counter = &atomic.Int64{}
		r.tokens[key] = counter
	}
	return counter
}

func (r *Registry) costCounter(providerID int64) *atomic.Int64 {
	r.mu.RLock()
	counter := r.cost[providerID]
	r.mu.RUnlock()
	if counter != nil {
		return counter
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if counter = r.cost[providerID]; counter == nil {
		counter = &atomic.Int64{}
		r.cost[providerID] = counter
	}
	return counter
}

// ObserveUpstreamError counts a fixed upstream failure reason.
func (r *Registry) ObserveUpstreamError(providerID int64, reason string) {
	if r == nil {
		return
	}
	key := errorKey{provider: providerID, reason: errorIndex(reason)}
	r.mu.RLock()
	counter := r.upstream[key]
	r.mu.RUnlock()
	if counter == nil {
		r.mu.Lock()
		if counter = r.upstream[key]; counter == nil {
			counter = &atomic.Int64{}
			r.upstream[key] = counter
		}
		r.mu.Unlock()
	}
	counter.Add(1)
}

// CacheHit and CacheMiss count response-cache lookups.
func (r *Registry) CacheHit() {
	if r != nil {
		r.cacheHits.Add(1)
	}
}

// CacheMiss counts a cacheable lookup that found no entry.
func (r *Registry) CacheMiss() {
	if r != nil {
		r.cacheMisses.Add(1)
	}
}

// InflightAdd adjusts the in-flight request gauge.
func (r *Registry) InflightAdd(delta int64) {
	if r != nil {
		r.inflight.Add(delta)
	}
}

// ProviderState is the dynamic breaker view for one provider.
type ProviderState struct {
	ID      int64
	Breaker int
}

// KeyState is the number of provider keys in one status.
type KeyState struct {
	ProviderID int64
	Status     string
	Count      int
}

// Runtime carries values collected outside the registry at scrape time.
type Runtime struct {
	Providers         []ProviderState
	Keys              []KeyState
	RequestLogDropped int64
	Started           time.Time
}

// Render writes the Prometheus text format. Samples are sorted so two scrapes
// of the same state produce the same bytes.
func (r *Registry) Render(w io.Writer, rt Runtime) error {
	var b strings.Builder
	b.WriteString("# HELP gorizon_requests_total Requests by provider, modality and status class.\n")
	b.WriteString("# TYPE gorizon_requests_total counter\n")
	for _, sample := range r.requestSamples() {
		fmt.Fprintf(&b, "gorizon_requests_total%s %d\n", sample.labels, int64(sample.value))
	}

	b.WriteString("# HELP gorizon_request_duration_seconds End-to-end request duration.\n")
	b.WriteString("# TYPE gorizon_request_duration_seconds histogram\n")
	r.renderHistograms(&b, "gorizon_request_duration_seconds", r.duration)

	b.WriteString("# HELP gorizon_ttft_seconds Time to upstream response headers.\n")
	b.WriteString("# TYPE gorizon_ttft_seconds histogram\n")
	r.renderHistograms(&b, "gorizon_ttft_seconds", r.ttft)

	b.WriteString("# HELP gorizon_tokens_total Prompt and completion tokens.\n")
	b.WriteString("# TYPE gorizon_tokens_total counter\n")
	for _, sample := range r.tokenSamples() {
		fmt.Fprintf(&b, "gorizon_tokens_total%s %d\n", sample.labels, int64(sample.value))
	}

	b.WriteString("# HELP gorizon_cost_total Estimated spend in the base currency.\n")
	b.WriteString("# TYPE gorizon_cost_total counter\n")
	for _, sample := range r.costSamples() {
		fmt.Fprintf(&b, "gorizon_cost_total%s %.6f\n", sample.labels, sample.value)
	}

	b.WriteString("# HELP gorizon_upstream_errors_total Upstream failures by reason.\n")
	b.WriteString("# TYPE gorizon_upstream_errors_total counter\n")
	for _, sample := range r.upstreamSamples() {
		fmt.Fprintf(&b, "gorizon_upstream_errors_total%s %d\n", sample.labels, int64(sample.value))
	}

	b.WriteString("# HELP gorizon_breaker_state Circuit breaker state: 0 closed, 1 half-open, 2 open.\n")
	b.WriteString("# TYPE gorizon_breaker_state gauge\n")
	providers := append([]ProviderState(nil), rt.Providers...)
	sort.Slice(providers, func(i, j int) bool { return providers[i].ID < providers[j].ID })
	for _, provider := range providers {
		fmt.Fprintf(&b, "gorizon_breaker_state{provider=\"%d\"} %d\n", provider.ID, provider.Breaker)
	}

	b.WriteString("# HELP gorizon_provider_keys Provider keys by live status.\n")
	b.WriteString("# TYPE gorizon_provider_keys gauge\n")
	keys := append([]KeyState(nil), rt.Keys...)
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].ProviderID != keys[j].ProviderID {
			return keys[i].ProviderID < keys[j].ProviderID
		}
		return keys[i].Status < keys[j].Status
	})
	for _, key := range keys {
		fmt.Fprintf(&b, "gorizon_provider_keys{provider=\"%d\",status=\"%s\"} %d\n", key.ProviderID, EscapeLabel(key.Status), key.Count)
	}

	b.WriteString("# HELP gorizon_requestlog_dropped_total Request log events dropped after write failures.\n")
	b.WriteString("# TYPE gorizon_requestlog_dropped_total counter\n")
	fmt.Fprintf(&b, "gorizon_requestlog_dropped_total %d\n", rt.RequestLogDropped)

	b.WriteString("# HELP gorizon_cache_hits_total Response cache hits.\n")
	b.WriteString("# TYPE gorizon_cache_hits_total counter\n")
	fmt.Fprintf(&b, "gorizon_cache_hits_total %d\n", r.cacheHits.Load())

	b.WriteString("# HELP gorizon_cache_misses_total Response cache misses.\n")
	b.WriteString("# TYPE gorizon_cache_misses_total counter\n")
	fmt.Fprintf(&b, "gorizon_cache_misses_total %d\n", r.cacheMisses.Load())

	b.WriteString("# HELP gorizon_inflight_requests Client requests currently being served.\n")
	b.WriteString("# TYPE gorizon_inflight_requests gauge\n")
	fmt.Fprintf(&b, "gorizon_inflight_requests %d\n", r.inflight.Load())

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	b.WriteString("# HELP go_goroutines Number of goroutines.\n")
	b.WriteString("# TYPE go_goroutines gauge\n")
	fmt.Fprintf(&b, "go_goroutines %d\n", runtime.NumGoroutine())
	b.WriteString("# HELP go_memstats_heap_inuse_bytes Heap bytes in use.\n")
	b.WriteString("# TYPE go_memstats_heap_inuse_bytes gauge\n")
	fmt.Fprintf(&b, "go_memstats_heap_inuse_bytes %d\n", mem.HeapInuse)
	b.WriteString("# HELP process_start_time_seconds Start time of the process since unix epoch.\n")
	b.WriteString("# TYPE process_start_time_seconds gauge\n")
	if !rt.Started.IsZero() {
		fmt.Fprintf(&b, "process_start_time_seconds %d\n", rt.Started.Unix())
	} else {
		b.WriteString("process_start_time_seconds 0\n")
	}

	_, err := io.WriteString(w, b.String())
	return err
}

type sample struct {
	labels string
	value  float64
}

func (r *Registry) requestSamples() []sample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	samples := make([]sample, 0, len(r.requests))
	for key, counter := range r.requests {
		samples = append(samples, sample{
			labels: fmt.Sprintf("{provider=\"%d\",modality=\"%s\",status_class=\"%s\"}",
				key.provider, modalityNames[key.modality], statusNames[key.status]),
			value: float64(counter.Load()),
		})
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].labels < samples[j].labels })
	return samples
}

func (r *Registry) tokenSamples() []sample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	samples := make([]sample, 0, len(r.tokens))
	for key, counter := range r.tokens {
		direction := "prompt"
		if key.direction == 1 {
			direction = "completion"
		}
		samples = append(samples, sample{
			labels: fmt.Sprintf("{provider=\"%d\",direction=\"%s\"}", key.provider, direction),
			value:  float64(counter.Load()),
		})
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].labels < samples[j].labels })
	return samples
}

func (r *Registry) costSamples() []sample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	samples := make([]sample, 0, len(r.cost))
	for provider, counter := range r.cost {
		samples = append(samples, sample{
			labels: fmt.Sprintf("{provider=\"%d\"}", provider),
			value:  float64(counter.Load()) / 1e6,
		})
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].labels < samples[j].labels })
	return samples
}

func (r *Registry) upstreamSamples() []sample {
	r.mu.RLock()
	defer r.mu.RUnlock()
	samples := make([]sample, 0, len(r.upstream))
	for key, counter := range r.upstream {
		samples = append(samples, sample{
			labels: fmt.Sprintf("{provider=\"%d\",reason=\"%s\"}", key.provider, errorReasons[key.reason]),
			value:  float64(counter.Load()),
		})
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].labels < samples[j].labels })
	return samples
}

func (r *Registry) renderHistograms(b *strings.Builder, name string, values map[int64]*histogram) {
	r.mu.RLock()
	providers := make([]int64, 0, len(values))
	for provider := range values {
		providers = append(providers, provider)
	}
	r.mu.RUnlock()
	sort.Slice(providers, func(i, j int) bool { return providers[i] < providers[j] })
	for _, provider := range providers {
		h := values[provider]
		cumulative := int64(0)
		for i, bound := range durationBuckets {
			cumulative += h.buckets[i].Load()
			fmt.Fprintf(b, "%s_bucket{provider=\"%d\",le=\"%g\"} %d\n", name, provider, bound, cumulative)
		}
		fmt.Fprintf(b, "%s_bucket{provider=\"%d\",le=\"+Inf\"} %d\n", name, provider, h.count.Load())
		fmt.Fprintf(b, "%s_sum{provider=\"%d\"} %.6f\n", name, provider, float64(h.sum.Load())/1e6)
		fmt.Fprintf(b, "%s_count{provider=\"%d\"} %d\n", name, provider, h.count.Load())
	}
}

// EscapeLabel escapes a Prometheus label value.
func EscapeLabel(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, "\n", `\n`)
	return strings.ReplaceAll(value, `"`, `\"`)
}
