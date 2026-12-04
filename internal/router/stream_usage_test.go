package router_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorizon-router/internal/customroute"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/ratelimit"
)

const (
	contentFrame = `data: {"choices":[{"delta":{"content":"hi"}}],"usage":null}` + "\n\n"
	usageFrame   = `data: {"choices":[],"usage":{"prompt_tokens":11,"completion_tokens":7}}` + "\n\n"
	doneFrame    = "data: [DONE]\n\n"
)

type bodyLog struct {
	mu     sync.Mutex
	bodies []string
}

func (l *bodyLog) add(r *http.Request, t *testing.T) string {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read upstream body: %v", err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.bodies = append(l.bodies, string(data))
	return string(data)
}

func streamChat(t *testing.T, upstream http.HandlerFunc, body string) (int, string) {
	t.Helper()
	server := httptest.NewServer(upstream)
	t.Cleanup(server.Close)
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", server.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
	})
	resp := f.request(t, http.MethodPost, f.server(t).URL+"/v1/chat/completions", strings.NewReader(body), "application/json")
	defer resp.Body.Close()
	return resp.StatusCode, readBody(t, resp)
}

func sse(t *testing.T, w http.ResponseWriter, frames ...string) {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	if _, err := io.WriteString(w, strings.Join(frames, "")); err != nil {
		t.Errorf("write: %v", err)
	}
}

func TestStreamAsksForUsageAndHidesItFromTheClient(t *testing.T) {
	log := &bodyLog{}
	status, got := streamChat(t, func(w http.ResponseWriter, r *http.Request) {
		log.add(r, t)
		sse(t, w, contentFrame, usageFrame, doneFrame)
	}, `{"model":"chat-model","stream":true,"messages":[]}`)

	if status != http.StatusOK || got != contentFrame+doneFrame {
		t.Errorf("client got %d %q", status, got)
	}
	if len(log.bodies) != 1 || !strings.Contains(log.bodies[0], `"include_usage":true`) {
		t.Errorf("upstream bodies = %q", log.bodies)
	}
}

func TestStreamKeepsUsageTheClientAskedFor(t *testing.T) {
	_, got := streamChat(t, func(w http.ResponseWriter, _ *http.Request) {
		sse(t, w, contentFrame, usageFrame, doneFrame)
	}, `{"model":"chat-model","stream":true,"stream_options":{"include_usage":true},"messages":[]}`)

	if got != contentFrame+usageFrame+doneFrame {
		t.Errorf("client got %q", got)
	}
}

func TestStreamRetriesWithoutARejectedUsageOption(t *testing.T) {
	log := &bodyLog{}
	status, got := streamChat(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(log.add(r, t), "stream_options") {
			http.Error(w, `{"error":{"message":"unknown field stream_options"}}`, http.StatusBadRequest)
			return
		}
		sse(t, w, contentFrame, doneFrame)
	}, `{"model":"chat-model","stream":true,"messages":[]}`)

	if status != http.StatusOK || got != contentFrame+doneFrame || len(log.bodies) != 2 {
		t.Errorf("status = %d, body = %q, upstream calls = %d", status, got, len(log.bodies))
	}
}

func TestStreamPassesOtherRejectionsThrough(t *testing.T) {
	calls := 0
	status, got := streamChat(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		http.Error(w, `{"error":{"message":"bad temperature"}}`, http.StatusBadRequest)
	}, `{"model":"chat-model","stream":true,"messages":[]}`)

	if status != http.StatusBadRequest || !strings.Contains(got, "bad temperature") || calls != 1 {
		t.Errorf("status = %d, body = %q, calls = %d", status, got, calls)
	}
}

func TestCustomRouteRetriesAThrottledKeyWithTheSameBody(t *testing.T) {
	log := &bodyLog{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r, t)
		if len(log.bodies) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(upstream.Close)
	routes := customroute.NewRegistry()
	routes.Sync([]customroute.Route{{Prefix: "/custom/svc", ProviderID: 1}})
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		keys:      []domain.ProviderKey{key(1, 1, "first"), key(2, 1, "second")},
		routes:    routes,
	})

	resp := f.request(t, http.MethodPost, f.server(t).URL+"/custom/svc/run", strings.NewReader(`{"job":1}`), "application/json")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	if len(log.bodies) != 2 || log.bodies[0] != `{"job":1}` || log.bodies[1] != `{"job":1}` {
		t.Errorf("upstream bodies = %q", log.bodies)
	}
}

// With a fallback available the first bytes are read ahead; they must be filtered
// and counted like the rest of the stream.
func TestHiddenUsageIsStillCountedBehindTheFirstByteGuard(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sse(t, w, contentFrame, usageFrame, doneFrame)
	}))
	t.Cleanup(upstream.Close)
	client := domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), TPMLimit: 18}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL), provider(2, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1), model(2, 2, "chat-model", 2)},
		keys:      []domain.ProviderKey{key(1, 1, "a"), key(2, 2, "b")},
		client:    client,
		limits:    ratelimit.NewRegistry(time.Now),
	})
	url := f.server(t).URL + "/v1/chat/completions"
	body := `{"model":"chat-model","stream":true,"messages":[]}`

	first := f.request(t, http.MethodPost, url, strings.NewReader(body), "application/json")
	defer first.Body.Close()
	if got := readBody(t, first); got != contentFrame+doneFrame {
		t.Fatalf("client got %q", got)
	}
	second := f.request(t, http.MethodPost, url, strings.NewReader(body), "application/json")
	defer second.Body.Close()
	if second.StatusCode != http.StatusTooManyRequests {
		t.Errorf("18 reported tokens did not fill the minute: %d", second.StatusCode)
	}
}

func TestStreamWithoutUsageStillCountsThePrompt(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sse(t, w, `data: {"choices":[{"delta":{"content":"`+strings.Repeat("b", 40)+`"}}]}`+"\n\n", doneFrame)
	}))
	t.Cleanup(upstream.Close)
	// Ten estimated prompt tokens and ten completion tokens fill a limit of 20;
	// the completion alone would not.
	client := domain.ClientKey{ID: 1, Name: "app", KeyHash: hashKey(testClientKey), TPMLimit: 20}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream.URL)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "a")},
		client:    client,
		limits:    ratelimit.NewRegistry(time.Now),
	})
	url := f.server(t).URL + "/v1/chat/completions"
	body := `{"model":"chat-model","stream":true,"messages":[{"role":"user","content":"` + strings.Repeat("a", 40) + `"}]}`

	first := f.request(t, http.MethodPost, url, strings.NewReader(body), "application/json")
	defer first.Body.Close()
	readBody(t, first)
	second := f.request(t, http.MethodPost, url, strings.NewReader(body), "application/json")
	defer second.Body.Close()
	if second.StatusCode != http.StatusTooManyRequests {
		t.Errorf("the prompt was not counted: %d", second.StatusCode)
	}
}
