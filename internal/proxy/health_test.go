package proxy_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gorizon-router/internal/proxy"
)

func TestHealthCheckerAcceptsAnOrigin4xxThroughAForwardProxy(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(origin.Close)
	forward := startForwardProxy(t, "health")

	state := proxy.NewState([]proxy.Config{{
		ID: 1, PoolID: 1, URL: forward, Protocol: proxy.ProtocolHTTP,
		Strategy: "round_robin", HealthCheckURL: origin.URL,
	}})
	proxy.NewHealthChecker(state, time.Second).Check(t.Context())

	health, ok := state.ProxyStatus(1)
	if !ok || !health.Alive {
		t.Fatalf("proxy through a real forward proxy = %+v, want alive after the origin answered 403", health)
	}
	if health.CheckedAt.IsZero() {
		t.Error("health check timestamp was not recorded")
	}

	resp, err := doGET(t, state, origin.URL, proxy.Route{PoolID: 1})
	if err != nil {
		t.Fatalf("request through proxy: %v", err)
	}
	defer drain(t, resp)
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d, want the origin 403", resp.StatusCode)
	}
}

func TestHealthCheckerRejectsProxyAuthRequiredThroughAForwardProxy(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(origin.Close)
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Proxy-Authenticate", `Basic realm="proxy"`)
		w.WriteHeader(http.StatusProxyAuthRequired)
	}))
	t.Cleanup(proxySrv.Close)

	state := proxy.NewState([]proxy.Config{{
		ID: 1, PoolID: 1, URL: "http://" + proxySrv.Listener.Addr().String(), Protocol: proxy.ProtocolHTTP,
		Strategy: "round_robin", HealthCheckURL: origin.URL,
	}})
	proxy.NewHealthChecker(state, time.Second).Check(t.Context())

	if health, _ := state.ProxyStatus(1); health.Alive {
		t.Fatal("proxy marked alive after a 407 from the proxy itself")
	}
}

func TestHealthCheckerFlipsAliveFlag(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: "http://" + ln.Addr().String(), Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	checker := proxy.NewHealthChecker(state, time.Second)

	if alive, ok := state.ProxyAlive(1); !ok || alive {
		t.Fatalf("fresh proxy alive=%v ok=%v, want dead and present", alive, ok)
	}

	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); !alive {
		t.Fatal("proxy not marked alive while its port listens")
	}

	ln.Close()
	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); alive {
		t.Fatal("proxy still alive after its port closed")
	}
}

func TestHealthCheckerUsesHTTPProbeThroughProxy(t *testing.T) {
	status := http.StatusNoContent
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(proxySrv.Close)

	state := proxy.NewState([]proxy.Config{{
		ID: 1, PoolID: 1, URL: proxySrv.URL, Protocol: proxy.ProtocolHTTP,
		Strategy: "round_robin", HealthCheckURL: "http://health.example/check",
	}})
	checker := proxy.NewHealthChecker(state, time.Second)

	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); !alive {
		t.Fatal("proxy not marked alive after a successful HTTP probe")
	}

	status = http.StatusProxyAuthRequired
	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); alive {
		t.Fatal("proxy still alive after it answered 407")
	}

	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests} {
		status = code
		checker.Check(t.Context())
		if alive, _ := state.ProxyAlive(1); !alive {
			t.Errorf("proxy marked dead after the target answered %d", code)
		}
	}

	status = http.StatusInternalServerError
	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); alive {
		t.Fatal("proxy still alive after it answered 500")
	}

	status = http.StatusFound
	checker.Check(t.Context())
	if alive, _ := state.ProxyAlive(1); !alive {
		t.Fatal("proxy marked dead after a 302 probe")
	}
}

func TestHealthCheckerDoesNotFollowRedirects(t *testing.T) {
	var canaryHits atomic.Int64
	canary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		canaryHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(canary.Close)

	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, canary.URL, http.StatusFound)
	}))
	t.Cleanup(origin.Close)
	forward := startForwardProxy(t, "health")

	state := proxy.NewState([]proxy.Config{{
		ID: 1, PoolID: 1, URL: forward, Protocol: proxy.ProtocolHTTP,
		Strategy: "round_robin", HealthCheckURL: origin.URL,
	}})
	proxy.NewHealthChecker(state, time.Second).Check(t.Context())

	if alive, _ := state.ProxyAlive(1); !alive {
		t.Fatal("proxy marked dead after a 302 probe")
	}
	if hits := canaryHits.Load(); hits != 0 {
		t.Errorf("health check followed the redirect %d times, want 0", hits)
	}
}

// The worker keeps pinging on a ticker and stops on cancellation.
func TestHealthCheckerWorkerTicksAndStops(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: "http://" + ln.Addr().String(), Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	checker := proxy.NewHealthChecker(state, 200*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		checker.Run(ctx, 10*time.Millisecond)
		close(done)
	}()

	// The immediate pass marks the proxy alive.
	deadline := time.Now().Add(5 * time.Second)
	for alive, _ := state.ProxyAlive(1); !alive; alive, _ = state.ProxyAlive(1) {
		if time.Now().After(deadline) {
			t.Fatal("worker never marked the proxy alive")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Closing the port makes the next tick mark it dead.
	ln.Close()
	deadline = time.Now().Add(5 * time.Second)
	for alive, _ := state.ProxyAlive(1); alive; alive, _ = state.ProxyAlive(1) {
		if time.Now().After(deadline) {
			t.Fatal("worker never marked the proxy dead")
		}
		time.Sleep(5 * time.Millisecond)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after cancel")
	}
}
