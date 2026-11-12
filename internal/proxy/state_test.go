package proxy_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"gorizon-router/internal/proxy"
)

func TestParseProtocol(t *testing.T) {
	for _, s := range []string{"http", "https", "socks5"} {
		if _, err := proxy.ParseProtocol(s); err != nil {
			t.Errorf("ParseProtocol(%q): %v", s, err)
		}
	}
	for _, s := range []string{"", "socks4", "quic"} {
		if _, err := proxy.ParseProtocol(s); err == nil {
			t.Errorf("ParseProtocol(%q) succeeded, want error", s)
		}
	}
}

// A route without a pool goes direct: no proxy involved, the origin is
// reachable, and the response comes back untouched.
func TestDirectRouteReachesOrigin(t *testing.T) {
	via := make(chan string, 4)
	origin := startOrigin(t, via)

	state := proxy.NewState(nil)
	resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1})
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	drain(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	select {
	case name := <-via:
		t.Errorf("origin saw proxy header %q on a direct route", name)
	default:
	}
}

// A healthy HTTP proxy carries the request; the origin observes the path.
func TestHTTPProxyCarriesRequest(t *testing.T) {
	via := make(chan string, 4)
	origin := startOrigin(t, via)
	proxyURL := startForwardProxy(t, "p1")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: proxyURL, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state)

	resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1})
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	drain(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	select {
	case name := <-via:
		if name != "p1" {
			t.Errorf("origin saw proxy %q, want p1", name)
		}
	case <-time.After(time.Second):
		t.Fatal("origin never received the request")
	}
}

// The kill switch: with a pool assigned and every proxy down, the request
// is blocked before dialing even though a direct route to the origin works.
func TestKillSwitchBlocksWhenPoolDown(t *testing.T) {
	via := make(chan string, 4)
	origin := startOrigin(t, via)

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: closedAddr(t), Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state) // the dial fails, the proxy stays dead

	_, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1})
	if !errors.Is(err, proxy.ErrKillSwitchTriggered) {
		t.Fatalf("err = %v, want ErrKillSwitchTriggered", err)
	}
	select {
	case name := <-via:
		t.Errorf("origin was reached directly (%q), kill switch leaked the real IP", name)
	default:
	}
}

// Sticky binding: the key's proxy is used even when rotation would pick the
// other one.
func TestStickyProxySelected(t *testing.T) {
	via := make(chan string, 8)
	origin := startOrigin(t, via)
	p1 := startForwardProxy(t, "p1")
	p2 := startForwardProxy(t, "p2")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
		{ID: 2, PoolID: 1, URL: p2, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state)

	for i := 0; i < 4; i++ {
		resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1, StickyProxyID: 2})
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		drain(t, resp)
	}
	for i := 0; i < 4; i++ {
		select {
		case name := <-via:
			if name != "p2" {
				t.Fatalf("sticky route used proxy %q, want p2 every time", name)
			}
		case <-time.After(time.Second):
			t.Fatalf("request %d never arrived", i)
		}
	}
}

// A dead sticky proxy blocks the request: rotation to another proxy is
// forbidden because a changed IP can ban a subscription account.
func TestDeadStickyProxyBlocksInsteadOfRotating(t *testing.T) {
	via := make(chan string, 4)
	origin := startOrigin(t, via)
	p1 := startForwardProxy(t, "p1")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
		{ID: 2, PoolID: 1, URL: closedAddr(t), Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state) // p1 alive, sticky p2 dead

	_, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1, StickyProxyID: 2})
	if !errors.Is(err, proxy.ErrKillSwitchTriggered) {
		t.Fatalf("err = %v, want ErrKillSwitchTriggered", err)
	}
	select {
	case name := <-via:
		t.Errorf("origin reached via %q despite dead sticky proxy", name)
	default:
	}
}

// Round robin splits traffic across the pool's healthy proxies.
func TestRoundRobinRotatesAcrossPool(t *testing.T) {
	via := make(chan string, 16)
	origin := startOrigin(t, via)
	p1 := startForwardProxy(t, "p1")
	p2 := startForwardProxy(t, "p2")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
		{ID: 2, PoolID: 1, URL: p2, Protocol: proxy.ProtocolHTTP, Strategy: "round_robin"},
	})
	healthy(t, state)

	const n = 6
	for i := 0; i < n; i++ {
		resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1})
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		drain(t, resp)
	}
	counts := map[string]int{}
	for i := 0; i < n; i++ {
		select {
		case name := <-via:
			counts[name]++
		case <-time.After(time.Second):
			t.Fatalf("request %d never arrived", i)
		}
	}
	if counts["p1"] != n/2 || counts["p2"] != n/2 {
		t.Errorf("distribution = %v, want %d each", counts, n/2)
	}
}

// Random strategy still serves every request through one of the proxies.
func TestRandomStrategyUsesAPoolProxy(t *testing.T) {
	via := make(chan string, 16)
	origin := startOrigin(t, via)
	p1 := startForwardProxy(t, "p1")
	p2 := startForwardProxy(t, "p2")

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: p1, Protocol: proxy.ProtocolHTTP, Strategy: "random"},
		{ID: 2, PoolID: 1, URL: p2, Protocol: proxy.ProtocolHTTP, Strategy: "random"},
	})
	healthy(t, state)

	for i := 0; i < 8; i++ {
		resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1})
		if err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
		drain(t, resp)
	}
	for i := 0; i < 8; i++ {
		select {
		case name := <-via:
			if name != "p1" && name != "p2" {
				t.Errorf("unknown proxy %q", name)
			}
		case <-time.After(time.Second):
			t.Fatalf("request %d never arrived", i)
		}
	}
}

// SOCKS5: the transport dials through the socks server and the server sees
// the origin as the requested target.
func TestSOCKS5TunnelsToOrigin(t *testing.T) {
	targets := make(chan string, 4)
	origin := startOrigin(t, nil)
	socksURL := startSocks5(t, targets)

	state := proxy.NewState([]proxy.Config{
		{ID: 1, PoolID: 1, URL: socksURL, Protocol: proxy.ProtocolSOCKS5, Strategy: "round_robin"},
	})
	healthy(t, state)

	resp, err := doGET(t, state, origin, proxy.Route{ProviderID: 1, PoolID: 1})
	if err != nil {
		t.Fatalf("RoundTrip: %v", err)
	}
	drain(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	select {
	case target := <-targets:
		want := hostPortOf(t, origin)
		if target != want {
			t.Errorf("socks server dialed %q, want %q", target, want)
		}
	case <-time.After(time.Second):
		t.Fatal("socks server never saw a CONNECT")
	}
}

// A request without a route must not dial anywhere.
func TestRoundTripWithoutRouteFails(t *testing.T) {
	state := proxy.NewState(nil)
	req, err := http.NewRequest(http.MethodGet, "http://example.invalid", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if _, err := state.RoundTrip(req.WithContext(context.Background())); !errors.Is(err, proxy.ErrNoRoute) {
		t.Fatalf("err = %v, want ErrNoRoute", err)
	}
}

func hostPortOf(t *testing.T, rawURL string) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		t.Fatalf("parse %q: %v", rawURL, err)
	}
	return req.URL.Host
}
