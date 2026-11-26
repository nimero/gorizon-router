// Package clientip resolves the real client address behind trusted reverse
// proxies. Headers count only from a peer in GORIZON_TRUSTED_PROXIES.
package clientip

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
)

// DefaultTrustedProxies is the loopback-only default.
const DefaultTrustedProxies = "127.0.0.1/32,::1/128"

// Resolver holds the trusted proxy networks.
type Resolver struct {
	trusted []*net.IPNet
}

type contextKey struct{}

// New parses a comma-separated list of IPs and CIDRs. An empty list falls back
// to the loopback default.
func New(raw string) (*Resolver, error) {
	if strings.TrimSpace(raw) == "" {
		raw = DefaultTrustedProxies
	}
	r := &Resolver{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			ip := net.ParseIP(part)
			if ip == nil {
				return nil, &net.ParseError{Type: "trusted proxy IP", Text: part}
			}
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			part = part + "/" + strconv.Itoa(bits)
		}
		_, network, err := net.ParseCIDR(part)
		if err != nil {
			return nil, err
		}
		r.trusted = append(r.trusted, network)
	}
	return r, nil
}

// Trusted reports whether an address belongs to a configured proxy network.
func (r *Resolver) Trusted(ip net.IP) bool {
	if r == nil || ip == nil {
		return false
	}
	for _, network := range r.trusted {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// ClientIP returns the best client address for a request.
func (r *Resolver) ClientIP(remoteAddr string, header http.Header) net.IP {
	remote := parseHost(remoteAddr)
	if remote == nil {
		return nil
	}
	if !r.Trusted(remote) {
		return remote
	}

	// Chain entries are appended left to right: walk back past trusted hops
	// and stop at the first address a proxy did not write. An unparsable hop
	// ends the walk: a value inserted before it cannot be trusted.
	var chain []string
	for _, value := range header.Values("X-Forwarded-For") {
		chain = append(chain, strings.Split(value, ",")...)
	}
	if len(chain) == 0 {
		if ip := net.ParseIP(strings.TrimSpace(header.Get("CF-Connecting-IP"))); ip != nil {
			return ip
		}
		if ip := net.ParseIP(strings.TrimSpace(header.Get("X-Real-IP"))); ip != nil {
			return ip
		}
		return remote
	}
	for i := len(chain) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(chain[i]))
		if ip == nil {
			return remote
		}
		if !r.Trusted(ip) {
			return ip
		}
	}
	return remote
}

func parseHost(remoteAddr string) net.IP {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return net.ParseIP(host)
	}
	return net.ParseIP(strings.Trim(remoteAddr, "[]"))
}

// Peer returns the address of the direct connection. Forwarding headers are
// not consulted: only this address decides whether a proxy is trusted.
func Peer(r *http.Request) net.IP {
	if r == nil {
		return nil
	}
	return parseHost(r.RemoteAddr)
}

// With stores the resolved address in a request context.
func With(ctx context.Context, ip net.IP) context.Context {
	return context.WithValue(ctx, contextKey{}, ip)
}

// From reads the address stored by With.
func From(ctx context.Context) net.IP {
	ip, _ := ctx.Value(contextKey{}).(net.IP)
	return ip
}

// String renders a stored address, or an empty string when absent.
func String(ctx context.Context) string {
	if ip := From(ctx); ip != nil {
		return ip.String()
	}
	return ""
}
