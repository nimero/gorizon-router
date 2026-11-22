package netguard_test

import (
	"errors"
	"testing"

	"gorizon-router/internal/netguard"
)

func TestControlBlocksMetadataAndKeepsLocalTraffic(t *testing.T) {
	blocked := []string{
		"169.254.169.254:80",
		"[fe80::1]:80",
		"[fd00:ec2::254]:80",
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
	}
	for _, address := range allowed {
		if err := netguard.Control("tcp", address, nil); err != nil {
			t.Errorf("Control(%q) = %v, want nil", address, err)
		}
	}
}
