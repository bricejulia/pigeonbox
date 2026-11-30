// Package ui serves the embedded single-page web application.
package ui

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

const placeholder = `<!doctype html><html><head><meta charset="utf-8"><title>pigeonbox</title></head>
<body style="font-family:system-ui;margin:3rem"><h1>pigeonbox</h1>
<p>The web UI was not built into this binary. Run <code>make web</code> then rebuild.</p>
<p>API docs: <a href="/api/docs">/api/docs</a></p></body></html>`

// Handler serves files from assets with SPA fallback to index.html for
// unknown paths. Hashed assets under _app/immutable are cached forever.
// If assets has no index.html, a placeholder page is served instead.
func Handler(assets fs.FS) http.Handler {
	if _, err := fs.Stat(assets, "index.html"); err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(placeholder))
		})
	}

	files := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}

		info, err := fs.Stat(assets, name)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, assets, "index.html")
			return
		}

		if strings.HasPrefix(name, "_app/immutable/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
