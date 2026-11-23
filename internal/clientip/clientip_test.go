package clientip_test

import (
	"net/http"
	"testing"

	"gorizon-router/internal/clientip"
)

func header(values map[string]string) http.Header {
	h := http.Header{}
	for key, value := range values {
		h.Set(key, value)
	}
	return h
}

func TestPublicPeerCannotSpoofForwardingHeaders(t *testing.T) {
	resolver, err := clientip.New("")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("203.0.113.10:54321", header(map[string]string{
		"X-Forwarded-For":  "10.0.0.1",
		"CF-Connecting-IP": "10.0.0.2",
	}))
	if ip.String() != "203.0.113.10" {
		t.Errorf("ip = %v, want the socket peer", ip)
	}
}

func TestTrustedProxyTakesTheRightmostUntrustedHop(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"X-Forwarded-For": "198.51.100.7, 10.0.0.5, 10.0.0.6",
	}))
	if ip.String() != "198.51.100.7" {
		t.Errorf("ip = %v, want 198.51.100.7", ip)
	}
}

func TestSpoofedLeftmostHopIsIgnored(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"X-Forwarded-For": "6.6.6.6, 203.0.113.9",
	}))
	if ip.String() != "203.0.113.9" {
		t.Errorf("ip = %v, want the hop the proxy appended", ip)
	}
}

func TestAllTrustedHopsFallBackToThePeer(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"X-Forwarded-For": "10.0.0.5",
	}))
	if ip.String() != "127.0.0.1" {
		t.Errorf("ip = %v, want the trusted peer", ip)
	}
}

func TestUnparsableHopStopsTheWalkAtThePeer(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"X-Forwarded-For": "6.6.6.6, unknown",
	}))
	if ip.String() != "127.0.0.1" {
		t.Errorf("ip = %v, want the socket peer after the invalid hop", ip)
	}
}

func TestSingleAddressHeadersYieldToXFF(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"X-Forwarded-For":  "10.0.0.5",
		"CF-Connecting-IP": "198.51.100.9",
		"X-Real-IP":        "198.51.100.10",
	}))
	if ip.String() != "127.0.0.1" {
		t.Errorf("ip = %v, want the trusted peer when XFF is present", ip)
	}
}

func TestCloudflareHeaderIsUsedWithoutXFF(t *testing.T) {
	resolver, err := clientip.New("127.0.0.1/32")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("127.0.0.1:54321", header(map[string]string{
		"CF-Connecting-IP": "198.51.100.9",
	}))
	if ip.String() != "198.51.100.9" {
		t.Errorf("ip = %v", ip)
	}
}

func TestIPv6LoopbackIsTrustedByDefault(t *testing.T) {
	resolver, err := clientip.New("")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ip := resolver.ClientIP("[::1]:54321", header(map[string]string{
		"X-Real-IP": "198.51.100.11",
	}))
	if ip.String() != "198.51.100.11" {
		t.Errorf("ip = %v", ip)
	}
}

func TestNewRejectsGarbage(t *testing.T) {
	if _, err := clientip.New("not-an-ip"); err == nil {
		t.Fatal("garbage trusted proxy was accepted")
	}
}
