// Package endpoint joins a provider base URL with a request path without
// duplicating a version prefix the base already carries.
package endpoint

import (
	"net/url"
	"strings"
)

// Join appends path to base. When the base ends with the same prefix the path
// starts with, for example base https://host/v1 and path /v1/chat/completions,
// the prefix is not repeated.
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
