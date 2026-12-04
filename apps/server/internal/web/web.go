// Package web serves the dashboard built into internal/web/dist.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var dist embed.FS

// Handler serves the built dashboard. Unknown paths fall back to index.html so
// client-side routes work; API-looking paths get a plain 404 instead.
func Handler() http.Handler {
	sub, _ := fs.Sub(dist, "dist")
	return handler(sub)
}

func handler(root fs.FS) http.Handler {
	files := http.FileServerFS(root)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		for _, prefix := range []string{"api/", "auth/", "mock/"} {
			if strings.HasPrefix(p+"/", prefix) {
				http.NotFound(w, r)
				return
			}
		}
		if p != "" {
			if f, err := root.Open(p); err == nil {
				f.Close()
				files.ServeHTTP(w, r)
				return
			}
		}
		index, err := fs.ReadFile(root, "index.html")
		if err != nil {
			http.Error(w, "dashboard is not built; run `make dashboard`", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(index)
	})
}
