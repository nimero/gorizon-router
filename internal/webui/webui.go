// Package webui serves the embedded admin interface.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var assets embed.FS

// Handler serves the embedded files rooted at the web directory.
func Handler() http.Handler {
	root, err := fs.Sub(assets, "web")
	if err != nil {
		panic("webui: embedded assets missing: " + err.Error())
	}
	return http.FileServer(http.FS(root))
}
