// Package netguard blocks outbound dials to cloud instance metadata while
// leaving loopback and private networks reachable for local Ollama and vLLM.
package netguard

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrMetadataAddress reports a dial that targeted a metadata endpoint.
var ErrMetadataAddress = errors.New("netguard: cloud metadata endpoint blocked")

var (
	metadataIPv6 = netip.MustParseAddr("fd00:ec2::254")
	// 0.0.0.0/8 reaches localhost on Linux and 100.64.0.0/10 carries the
	// Alibaba metadata address 100.100.100.200.
	blockedIPv4 = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
	}
)

// Control rejects link-local unicast, which covers 169.254.0.0/16 and
// fe80::/10, the unspecified address, 0.0.0.0/8, CGNAT 100.64.0.0/10 and the
// AWS IPv6 metadata address. A zone suffix such as fe80::1%eth0 is handled.
func Control(network, address string, _ syscall.RawConn) error {
	switch network {
	case "tcp", "tcp4", "tcp6":
	default:
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return nil
	}
	addr = addr.Unmap().WithZone("")
	if addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr == metadataIPv6 {
		return fmt.Errorf("%w: %s", ErrMetadataAddress, addr)
	}
	if addr.Is4() {
		for _, prefix := range blockedIPv4 {
			if prefix.Contains(addr) {
				return fmt.Errorf("%w: %s", ErrMetadataAddress, addr)
			}
		}
	}
	return nil
}

// Dialer is the outbound dialer with the metadata guard installed.
func Dialer() *net.Dialer {
	return &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   Control,
	}
}

// Transport keeps connections alive across requests and applies the guard.
func Transport() *http.Transport {
	return &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         Dialer().DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        512,
		MaxIdleConnsPerHost: 64,
		IdleConnTimeout:     90 * time.Second,
	}
}

// SameOriginRedirect stops after ten hops and refuses scheme or host changes,
// so a provider credential cannot follow a redirect to another origin.
func SameOriginRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("netguard: stopped after 10 redirects")
	}
	origin := via[0].URL
	if req.URL.Scheme != origin.Scheme || req.URL.Host != origin.Host {
		return errors.New("netguard: redirect to another origin blocked")
	}
	return nil
}

// Client builds an HTTP client with the guard and the same-origin policy.
func Client(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		Transport:     Transport(),
		CheckRedirect: SameOriginRedirect,
	}
}
