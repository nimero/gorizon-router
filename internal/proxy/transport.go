package proxy

import (
	"context"
	"net"
	"net/http"
	"net/url"

	"golang.org/x/net/proxy"
)

// buildTransport returns a lazily created, connection-pooling transport for
// one proxy. For http/https it points the standard proxy machinery at the
// proxy URL (which also handles Proxy-Authorization from URL userinfo); for
// socks5 it overrides DialContext with the socks dialer.
func buildTransport(e *entry) *http.Transport {
	tr := &http.Transport{}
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
