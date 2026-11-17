package domain

import (
	"fmt"
	"net"
	"strings"
)

// IPACL is a parsed allow-list of IP addresses and CIDR networks. The zero
// value allows every address, which is the default for new client keys.
type IPACL struct {
	networks []*net.IPNet
}

// ParseIPACL turns stored strings into networks. A bare address becomes a
// single-host network.
func ParseIPACL(values []string) (IPACL, error) {
	var acl IPACL
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if !strings.Contains(value, "/") {
			ip := net.ParseIP(value)
			if ip == nil {
				return IPACL{}, fmt.Errorf("domain: invalid allowed ip %q", raw)
			}
			bits := 8 * net.IPv6len
			if ip.To4() != nil {
				bits = 8 * net.IPv4len
			}
			value = fmt.Sprintf("%s/%d", ip.String(), bits)
		}
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			return IPACL{}, fmt.Errorf("domain: invalid allowed ip %q: %w", raw, err)
		}
		acl.networks = append(acl.networks, network)
	}
	return acl, nil
}

// Empty reports whether the allow-list is absent.
func (a IPACL) Empty() bool {
	return len(a.networks) == 0
}

// Allows reports whether an address passes the allow-list.
func (a IPACL) Allows(ip net.IP) bool {
	if a.Empty() {
		return true
	}
	if ip == nil {
		return false
	}
	for _, network := range a.networks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// Strings returns the configured networks in CIDR form.
func (a IPACL) Strings() []string {
	if a.Empty() {
		return nil
	}
	out := make([]string, 0, len(a.networks))
	for _, network := range a.networks {
		out = append(out, network.String())
	}
	return out
}
