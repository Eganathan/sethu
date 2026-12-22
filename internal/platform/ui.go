package platform

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/Eganathan/sethu/ui"
)

// uiFiles is the folder named by ui_dir, or else the UI built into the
// program; nil if there is neither.
func (p *Platform) uiFiles() fs.FS {
	var files fs.FS
	if p.Cfg.UIDir != "" {
		files = os.DirFS(p.Cfg.UIDir)
	} else if sub, err := fs.Sub(ui.Dist, "dist"); err == nil {
		files = sub
	}
	if files == nil {
		return nil
	}
	if _, err := fs.Stat(files, "index.html"); err != nil {
		if p.Cfg.UIDir != "" {
			p.Log.Warn("UI not served: no index.html (run make ui)", "ui_dir", p.Cfg.UIDir)
		}
		return nil
	}
	return files
}

// uiRoutes serves the UI. Files are read only when asked for, so it costs
// nothing while nobody is looking.
func (p *Platform) uiRoutes(mux *http.ServeMux) {
	files := p.uiFiles()
	if files == nil {
		return
	}
	mux.Handle("GET /{$}", http.RedirectHandler("/ui/", http.StatusFound))
	mux.Handle("GET /ui/", http.StripPrefix("/ui/", guarded(files)))
}

// guarded serves files without listings or hidden files.
func guarded(files fs.FS) http.Handler {
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
			http.NotFound(w, r)
			return
		}
		if info, err := fs.Stat(files, name); name != "" && err == nil && info.IsDir() {
			http.NotFound(w, r)
			return
		}
		// The page holds the key: it may load and call only this server, apart
		// from the icon, which is an image on the project's own site.
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' https://projects.eknath.dev; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-cache")
		server.ServeHTTP(w, r)
	})
}
