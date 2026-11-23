package clientip_test

import (
	"net/http"
	"testing"

	"gorizon-router/internal/clientip"
)

func FuzzClientIP(f *testing.F) {
	for _, seed := range []struct {
		remote  string
		forward string
	}{
		{"127.0.0.1:54321", "198.51.100.7, 10.0.0.5"},
		{"203.0.113.10:1234", "6.6.6.6, unknown"},
		{"127.0.0.1:1", ""},
	} {
		f.Add(seed.remote, seed.forward)
	}
	resolver, err := clientip.New("127.0.0.1/32,10.0.0.0/8")
	if err != nil {
		f.Fatalf("resolver: %v", err)
	}
	f.Fuzz(func(t *testing.T, remote, forwarded string) {
		header := http.Header{}
		if forwarded != "" {
			header.Set("X-Forwarded-For", forwarded)
		}
		ip := resolver.ClientIP(remote, header)
		_ = ip
	})
}
