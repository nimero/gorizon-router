package router_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/domain"
	"gorizon-router/internal/livetail"
)

func TestLiveTailRequiresTheAdminToken(t *testing.T) {
	f := newFixture(fixtureOpts{
		providers:  []domain.Provider{provider(1, "openai", "https://unused")},
		live:       livetail.NewHub(),
		adminToken: "secret",
	})
	srv := f.server(t)

	resp, err := http.Get(srv.URL + "/admin/logs/stream")
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestLiveTailStreamsRequestEvents(t *testing.T) {
	var calls atomic.Int64
	upstream := newCountingUpstream(t, &calls)
	f := newFixture(fixtureOpts{
		providers:  []domain.Provider{provider(1, "openai", upstream)},
		models:     []domain.Model{model(1, 1, "chat-model", 1)},
		keys:       []domain.ProviderKey{key(1, 1, "upstream-key")},
		live:       livetail.NewHub(),
		adminToken: "secret",
	})
	srv := f.server(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/admin/logs/stream", nil)
	req.Header.Set("Authorization", "Bearer secret")
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", stream.StatusCode)
	}

	go func() {
		resp := f.request(t, "POST", srv.URL+"/v1/chat/completions",
			strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
		readBody(t, resp)
	}()

	lines := make(chan string, 1)
	go func() {
		reader := bufio.NewReader(stream.Body)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if strings.TrimSpace(line) != "" {
				lines <- line
				return
			}
		}
	}()

	select {
	case line := <-lines:
		if !strings.Contains(line, "chat-model") || !strings.HasPrefix(line, "data: ") {
			t.Errorf("event = %q, want a data line with the model", line)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no live event arrived")
	}
}
