// Package endpoint joins a provider base URL with a request path without
// duplicating a version prefix the base already carries.
package endpoint

import (
	"net/url"
	"strings"
)

// Origin returns scheme://host of a base URL without its path. Probe paths are
// absolute: a provider that serves /v1 expects /user/balance, not
// /v1/user/balance.
func Origin(base string) string {
	parsed, err := url.Parse(strings.TrimSpace(base))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

// Join appends path to base without repeating a version prefix both share,
// such as /v1.
func Join(base, path string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	path = "/" + strings.TrimLeft(strings.TrimSpace(path), "/")
	if base == "" {
		return path
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return base + path
	}
	basePath := strings.TrimRight(parsed.Path, "/")
	if basePath != "" && strings.HasPrefix(path, basePath+"/") {
		path = strings.TrimPrefix(path, basePath)
	}
	return base + path
}
