package httpx

import (
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// Static serves the built frontend from web. A nil web returns a plain-text
// build hint instead of breaking a fresh checkout.
func Static(web fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if web == nil {
			writeBuildHint(w, r)
			return
		}

		requested := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if requested == "" || requested == "." {
			requested = "index.html"
		}
		if info, err := fs.Stat(web, requested); err == nil && !info.IsDir() {
			serveWebFile(w, r, web, requested)
			return
		}
		if info, err := fs.Stat(web, "index.html"); err == nil && !info.IsDir() {
			serveWebFile(w, r, web, "index.html")
			return
		}
		writeBuildHint(w, r)
	})
}

func serveWebFile(w http.ResponseWriter, r *http.Request, web fs.FS, name string) {
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFileFS(w, r, web, name)
}

func writeBuildHint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, "前端尚未构建，请运行 bun run build:web\n")
	}
}
