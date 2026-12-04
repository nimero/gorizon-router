package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeReportsSlowAndRefusingProxies(t *testing.T) {
	// The test server stands in for the proxy: a plain HTTP proxy receives the
	// absolute request for the health URL.
	var delay, status atomic.Int64
	status.Store(http.StatusNoContent)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(time.Duration(delay.Load()))
		w.WriteHeader(int(status.Load()))
	}))
	t.Cleanup(server.Close)

	check := func(config Config, timeout time.Duration) ProxyHealth {
		state := NewState([]Config{config})
		NewHealthChecker(state, timeout).Check(context.Background())
		health, ok := state.ProxyStatus(config.ID)
		if !ok {
			t.Fatal("the proxy is missing")
		}
		return health
	}
	config := Config{ID: 1, PoolID: 1, URL: server.URL, Protocol: ProtocolHTTP, HealthCheckURL: "http://health.invalid/204"}

	if got := check(config, 0); !got.Alive || got.Reason != "" {
		t.Errorf("working proxy = %+v", got)
	}
	status.Store(http.StatusProxyAuthRequired)
	if got := check(config, 0); got.Alive || got.Reason != ReasonAuth {
		t.Errorf("rejected login = %+v", got)
	}
	status.Store(http.StatusNoContent)
	delay.Store(int64(200 * time.Millisecond))
	if got := check(config, 20*time.Millisecond); got.Alive || got.Reason != ReasonTimeout {
		t.Errorf("slow proxy = %+v", got)
	}
	delay.Store(0)
	wrong := config
	wrong.URL = "https" + server.URL[len("http"):]
	wrong.Protocol = ProtocolHTTPS
	if got := check(wrong, 0); got.Alive || got.Reason != ReasonTLSToProxy {
		t.Errorf("plain proxy set as https = %+v", got)
	}
}
