package proxy

import (
	"context"
	"errors"
	"net"
	"strings"
	"syscall"
)

// Reasons a probe fails. They are fixed codes: raw errors can carry the proxy
// address and credentials, which must not reach the UI or logs.
const (
	ReasonTimeout     = "timeout"
	ReasonAuth        = "auth"
	ReasonTLSToProxy  = "tls_to_proxy"
	ReasonRefused     = "refused"
	ReasonDNS         = "dns"
	ReasonTargetError = "target_error"
	ReasonOther       = "other"
)

func failureReason(err error, proto Protocol) string {
	text := strings.ToLower(err.Error())
	var (
		netErr net.Error
		dnsErr *net.DNSError
	)
	switch {
	case strings.Contains(text, "proxy authentication required") ||
		strings.Contains(text, "authentication failed") ||
		strings.Contains(text, "no acceptable authentication"):
		return ReasonAuth
	// An "https" proxy that is really plain HTTP fails the TLS handshake.
	case proto == ProtocolHTTPS && (strings.Contains(text, "http response to https client") ||
		strings.Contains(text, "first record does not look like a tls handshake")):
		return ReasonTLSToProxy
	case errors.As(err, &dnsErr):
		return ReasonDNS
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()):
		return ReasonTimeout
	case errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(text, "refused"):
		return ReasonRefused
	}
	return ReasonOther
}
