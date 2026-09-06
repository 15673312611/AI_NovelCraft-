package web

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// NewHandler serves the embedded Vite build and falls back to index.html for
// client-side routes handled by React Router.
func NewHandler() http.Handler {
	files, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "embedded frontend is unavailable", http.StatusInternalServerError)
		})
	}

	fileServer := http.FileServer(http.FS(files))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assetPath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if assetPath != "" && assetPath != "." && isRegularFile(files, assetPath) {
			fileServer.ServeHTTP(w, r)
			return
		}

		// Let http.FileServer resolve the directory index itself. Rewriting to
		// /index.html would make FileServer redirect back to ./, which loops
		// forever for every client-side React route.
		indexRequest := r.Clone(r.Context())
		indexRequest.URL.Path = "/"
		indexRequest.URL.RawPath = ""
		fileServer.ServeHTTP(w, indexRequest)
	})
}

func isRegularFile(files fs.FS, name string) bool {
	if !fs.ValidPath(name) {
		return false
	}

	file, err := files.Open(name)
	if err != nil {
		return false
	}
	defer file.Close()

	info, err := file.Stat()
	return err == nil && !info.IsDir()
}
