package netguard_test

import (
	"errors"
	"net/http"
	"testing"

	"gorizon-router/internal/netguard"
)

func TestSameOriginRedirectRejectsAnotherOrigin(t *testing.T) {
	origin, err := http.NewRequest(http.MethodGet, "https://api.example/v1/chat", nil)
	if err != nil {
		t.Fatalf("origin request: %v", err)
	}
	via := []*http.Request{origin}

	same, err := http.NewRequest(http.MethodGet, "https://api.example/v1/other", nil)
	if err != nil {
		t.Fatalf("same-origin request: %v", err)
	}
	if err := netguard.SameOriginRedirect(same, via); err != nil {
		t.Errorf("same-origin redirect rejected: %v", err)
	}

	for _, target := range []string{"https://evil.example/v1/chat", "http://api.example/v1/chat"} {
		other, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			t.Fatalf("redirect request %q: %v", target, err)
		}
		if err := netguard.SameOriginRedirect(other, via); err == nil {
			t.Errorf("redirect to %q was allowed", target)
		}
	}
}

func TestControlBlocksMetadataAndKeepsLocalTraffic(t *testing.T) {
	blocked := []string{
		"169.254.169.254:80",
		"[::ffff:169.254.169.254]:80",
		"[fe80::1]:80",
		"[fe80::1%eth0]:80",
		"[fd00:ec2::254]:80",
		"0.0.0.0:80",
		"100.100.100.200:80",
		"[::]:80",
	}
	for _, address := range blocked {
		if err := netguard.Control("tcp", address, nil); !errors.Is(err, netguard.ErrMetadataAddress) {
			t.Errorf("Control(%q) = %v, want a metadata error", address, err)
		}
	}
	allowed := []string{
		"127.0.0.1:11434",
		"10.0.0.5:8080",
		"192.168.1.10:443",
		"[::1]:8080",
		"0.1.2.3:80",
		"100.63.255.255:80",
		"100.64.0.1:11434",
		"100.128.0.0:80",
		"203.0.113.5:443",
	}
	for _, address := range allowed {
		if err := netguard.Control("tcp", address, nil); err != nil {
			t.Errorf("Control(%q) = %v, want nil", address, err)
		}
	}
}
