package proxy

import (
	"context"
	"net"
	"net/http"
	"net/url"

	"golang.org/x/net/proxy"
)

// buildTransport returns a connection-pooling transport for one proxy. socks5
// uses a dialer; http and https use the standard proxy hook.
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
