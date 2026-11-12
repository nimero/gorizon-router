package proxy_test

import (
	"context"
	"net"
	"testing"
	"time"

	"gorizon-router/internal/proxy"
)

// The health checker flips a proxy to alive while its port accepts
// connections and back to dead after the port closes.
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
