package router_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"gorizon-router/internal/adminauth"
	"gorizon-router/internal/domain"
	"gorizon-router/internal/livetail"
)

func TestAdminSessionReportsAuthenticationWithoutA401(t *testing.T) {
	_, srv := adminFixture(t)

	anonymous, err := http.Get(srv.URL + "/admin/session")
	if err != nil {
		t.Fatalf("session: %v", err)
	}
	body := readBody(t, anonymous)
	anonymous.Body.Close()
	if anonymous.StatusCode != http.StatusOK || !strings.Contains(body, `"authenticated":false`) || !strings.Contains(body, `"login_enabled":true`) {
		t.Errorf("anonymous session = %d %s", anonymous.StatusCode, body)
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/session", nil)
	req.AddCookie(loginCookie(t, srv))
	authorized, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("authorized session: %v", err)
	}
	defer authorized.Body.Close()
	body = readBody(t, authorized)
	if authorized.StatusCode != http.StatusOK || !strings.Contains(body, `"authenticated":true`) {
		t.Errorf("authorized session = %d %s", authorized.StatusCode, body)
	}
}

func TestAdminLoginSetsCookieAndUnlocksLiveTail(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	auth := adminauth.New(hash, []byte("signing-key"), time.Hour, nil)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		live:      livetail.NewHub(),
		admin:     auth,
	})
	srv := f.server(t)

	wrong, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"nope"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	wrong.Body.Close()
	if wrong.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", wrong.StatusCode)
	}

	right, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"hunter2"}`))
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	right.Body.Close()
	if right.StatusCode != http.StatusOK {
		t.Fatalf("login status = %d, want 200", right.StatusCode)
	}
	cookies := right.Cookies()
	if len(cookies) == 0 || cookies[0].Name != adminauth.CookieName || !cookies[0].HttpOnly {
		t.Fatalf("cookies = %+v, want an HttpOnly admin cookie", cookies)
	}

	streamReq, _ := http.NewRequest(http.MethodGet, srv.URL+"/admin/logs/stream", nil)
	streamReq.AddCookie(cookies[0])
	stream, err := http.DefaultClient.Do(streamReq)
	if err != nil {
		t.Fatalf("stream with cookie: %v", err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Errorf("stream status = %d, want 200 with a valid cookie", stream.StatusCode)
	}
}

func TestBruteForceBlocksTheSixthLogin(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	auth := adminauth.New(hash, []byte("signing-key"), time.Hour, nil)

	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		admin:     auth,
	})
	srv := f.server(t)

	for i := 0; i < 5; i++ {
		resp, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"wrong"}`))
		if err != nil {
			t.Fatalf("attempt %d: %v", i, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i, resp.StatusCode)
		}
	}
	resp, err := http.Post(srv.URL+"/admin/login", "application/json", strings.NewReader(`{"password":"wrong"}`))
	if err != nil {
		t.Fatalf("sixth attempt: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Errorf("sixth attempt status = %d, want 429", resp.StatusCode)
	}
}

func TestAdminResponsesCarrySecurityHeaders(t *testing.T) {
	_, srv := adminFixture(t)
	for _, path := range []string{"/admin/session", "/admin/"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		resp.Body.Close()
		header := resp.Header
		if got := header.Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") || !strings.Contains(got, "font-src 'self'") {
			t.Errorf("%s CSP = %q", path, got)
		}
		if header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s nosniff = %q", path, header.Get("X-Content-Type-Options"))
		}
		if header.Get("Referrer-Policy") != "no-referrer" {
			t.Errorf("%s referrer = %q", path, header.Get("Referrer-Policy"))
		}
		if header.Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s frame options = %q", path, header.Get("X-Frame-Options"))
		}
	}
}

func TestLiveTailRequiresAdminSession(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", "https://unused")},
		live:      livetail.NewHub(),
		admin:     adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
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
	hash, err := bcrypt.GenerateFromPassword([]byte("hunter2"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt: %v", err)
	}
	f := newFixture(fixtureOpts{
		providers: []domain.Provider{provider(1, "openai", upstream)},
		models:    []domain.Model{model(1, 1, "chat-model", 1)},
		keys:      []domain.ProviderKey{key(1, 1, "upstream-key")},
		live:      livetail.NewHub(),
		admin:     adminauth.New(hash, []byte("signing-key"), time.Hour, nil),
	})
	srv := f.server(t)
	cookie := loginCookie(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/admin/logs/stream", nil)
	req.AddCookie(cookie)
	stream, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", stream.StatusCode)
	}
	reader := bufio.NewReader(stream.Body)
	initial, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read stream greeting: %v", err)
	}
	if strings.TrimSpace(initial) != ": connected" {
		t.Fatalf("stream greeting = %q", initial)
	}

	go func() {
		resp := f.request(t, "POST", srv.URL+"/v1/chat/completions",
			strings.NewReader(`{"model":"chat-model","messages":[]}`), "application/json")
		readBody(t, resp)
	}()

	lines := make(chan string, 1)
	go func() {
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(line, ":") {
				continue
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
