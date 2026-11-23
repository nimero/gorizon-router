// Package webui serves the embedded admin interface.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed web
var assets embed.FS

// Handler serves the embedded assets. Revalidation on every load keeps a
// cached CSS or JS file from outliving the build.
func Handler() http.Handler {
	root, err := fs.Sub(assets, "web")
	if err != nil {
		panic("webui: embedded assets missing: " + err.Error())
	}
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		if strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		}
		files.ServeHTTP(w, r)
	})
}

// Index serves the admin document for routes such as /admin/setup that must
// load the SPA without a matching static file.
func Index() http.Handler {
	root, err := fs.Sub(assets, "web")
	if err != nil {
		panic("webui: embedded assets missing: " + err.Error())
	}
	files := http.FileServer(http.FS(root))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache, must-revalidate")
		clone := r.Clone(r.Context())
		clone.URL.Path = "/"
		files.ServeHTTP(w, clone)
	})
}
