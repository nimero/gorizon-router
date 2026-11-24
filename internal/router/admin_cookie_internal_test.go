package router

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"gorizon-router/internal/clientip"
)

func TestAdminCookieSecureIgnoresForwardedProtoFromUntrustedPeer(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("clientip: %v", err)
	}
	server := &Server{clientIP: resolver}
	req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	req = req.WithContext(clientip.With(req.Context(), net.ParseIP("203.0.113.7")))
	if server.adminCookieSecure(req) {
		t.Fatal("untrusted peer spoofed X-Forwarded-Proto and made the cookie Secure")
	}

	req = req.WithContext(clientip.With(req.Context(), net.ParseIP("127.0.0.1")))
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
