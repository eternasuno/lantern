package httpserver

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

func (s *server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)

		return
	}

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" || name == "index.html" || path.Ext(name) == "" {
		s.serveIndex(w, r)

		return
	}

	info, err := fs.Stat(s.cfg.StaticFS, name)
	if err != nil || info.IsDir() {
		http.NotFound(w, r)

		return
	}

	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", immutableCacheControl)
	} else {
		w.Header().Set("Cache-Control", indexCacheControl)
	}

	if path.Ext(name) == ".webmanifest" {
		w.Header().Set("Content-Type", "application/manifest+json")
	}

	http.ServeFileFS(w, r, s.cfg.StaticFS, name)
}

func (s *server) serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", indexCacheControl)
	w.Header().Set("Content-Security-Policy", indexCSP)
	w.Header().Set("Referrer-Policy", indexReferrerPolicy)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFileFS(w, r, s.cfg.StaticFS, "index.html")
}
