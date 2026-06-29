package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// spaHandler serves static assets from dir and falls back to index.html for
// client-side routes so the React single-page app handles its own routing.
func spaHandler(dir string, fs http.Handler) http.Handler {
	index := filepath.Join(dir, "index.html")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// API/WS routes are registered separately; this only handles the rest.
		clean := filepath.Clean(r.URL.Path)
		candidate := filepath.Join(dir, clean)

		if !strings.HasPrefix(candidate, filepath.Clean(dir)) {
			http.Error(w, "invalid path", http.StatusBadRequest)
			return
		}

		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			fs.ServeHTTP(w, r)
			return
		}
		http.ServeFile(w, r, index)
	})
}
