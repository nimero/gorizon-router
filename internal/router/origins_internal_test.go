package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"gorizon-router/internal/clientip"
)

func TestAdminOriginAllowedTrustsForwardedHostFromThePeer(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("clientip: %v", err)
	}
	server := &Server{clientIP: resolver}

	req := httptest.NewRequest(http.MethodPost, "/admin/login", nil)
	req.Host = "10.0.0.5:8080"
	req.RemoteAddr = "127.0.0.1:40000"
	req.Header.Set("X-Forwarded-For", "203.0.113.50")
	req.Header.Set("X-Forwarded-Host", "admin.example.com")
	req.Header.Set("Origin", "https://admin.example.com")
	if !server.adminOriginAllowed(req) {
		t.Fatal("a trusted proxy forwarded the admin host and the origin was rejected")
	}

	req.RemoteAddr = "203.0.113.50:40000"
	if server.adminOriginAllowed(req) {
		t.Fatal("an untrusted peer set X-Forwarded-Host and the origin was accepted")
	}
}
