package router

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorizon-router/internal/clientip"
)

// Trust belongs to the peer, not to the resolved client address: a trusted
// proxy forwards an untrusted client and must still count as a proxy.
func TestAdminCookieSecureIgnoresForwardedProtoFromUntrustedPeer(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("clientip: %v", err)
	}
	server := &Server{clientIP: resolver}

	req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	req.RemoteAddr = "203.0.113.7:40000"
	req.Header.Set("X-Forwarded-Proto", "https")
	if server.adminCookieSecure(req) {
		t.Fatal("untrusted peer spoofed X-Forwarded-Proto and made the cookie Secure")
	}

	req.RemoteAddr = "127.0.0.1:40000"
	if !server.adminCookieSecure(req) {
		t.Fatal("trusted HTTPS proxy did not make the cookie Secure")
	}
}

func TestAdminCookieSecureUsesDirectTLSAndTheExplicitSetting(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	req.TLS = &tls.ConnectionState{}
	if !server.adminCookieSecure(req) {
		t.Fatal("direct TLS did not make the cookie Secure")
	}

	server = &Server{cookieSecure: true}
	req = httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	if !server.adminCookieSecure(req) {
		t.Fatal("the explicit cookie setting did not make the cookie Secure")
	}
}
