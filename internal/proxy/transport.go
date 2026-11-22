package proxy

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/proxy"

	"gorizon-router/internal/netguard"
)

// Header and TLS handshakes are bounded even when a caller forgets a context
// deadline. Long response bodies are governed by the caller's idle watchdog.
const (
	responseHeaderTimeout = 60 * time.Second
	tlsHandshakeTimeout   = 10 * time.Second
)

// buildTransport returns a connection-pooling transport for one proxy. socks5
// uses a dialer; http and https use the standard proxy hook.
func buildTransport(e *entry) *http.Transport {
	tr := &http.Transport{
		DialContext:           netguard.Dialer().DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          512,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       90 * time.Second,
		ResponseHeaderTimeout: responseHeaderTimeout,
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
	}
	switch e.proto {
	case ProtocolSOCKS5:
		if cd, ok := e.dialer.(proxy.ContextDialer); ok {
			tr.DialContext = cd.DialContext
		} else {
			tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				return e.dialer.Dial(network, addr)
			}
		}
	default:
		u := e.url
		tr.Proxy = func(*http.Request) (*url.URL, error) { return u, nil }
	}
	return tr
}
