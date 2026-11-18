// Package webui serves the embedded admin interface.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed web
var assets embed.FS

// Handler serves the embedded files rooted at the web directory. The assets
// ship inside the binary, so a revalidation on every load keeps a cached CSS or
// JS file from outliving the build that replaced it.
func Handler() http.Handler {
	root, err := fs.Sub(assets, "web")
	if err != nil {
		panic("webui: embedded assets missing: " + err.Error())
	}
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		files.ServeHTTP(w, r)
	})
}
