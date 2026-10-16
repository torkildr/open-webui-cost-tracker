package api

import (
	"bytes"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"owui-cost-tracker/internal/config"
	"owui-cost-tracker/internal/store"
)

// Server bundles the dependencies shared by all HTTP handlers.
type Server struct {
	cfg   config.Config
	store *store.Store
	web   fs.FS
}

func NewServer(cfg config.Config, st *store.Store, web fs.FS) *Server {
	return &Server{cfg: cfg, store: st, web: web}
}

// Handler builds the full HTTP handler: API routes plus the embedded SPA,
// mounted under cfg.BasePath. Only the routes on the public mux skip auth.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/usage", s.handleUsage)
	mux.HandleFunc("GET /api/models", s.handleModels)
	mux.HandleFunc("GET /api/users", s.handleUsers)
	mux.HandleFunc("GET /api/me", s.handleMe)
	mux.HandleFunc("GET /api/model-image", s.handleModelImage)
	mux.HandleFunc("GET /api/chat-distribution", s.handleChatDistribution)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})

	public := http.NewServeMux()
	public.HandleFunc("GET /api/health", s.handleHealth)
	if s.web != nil {
		rendered := renderAssets(s.web, s.cfg.BasePath)
		mux.Handle("GET /", spaHandler(s.web, s.cfg.BasePath, rendered))
		public.Handle("GET /"+integrationDir+"/{name}", integrationHandler(integrationAssets(s.web, rendered)))
	}
	public.Handle("/", s.requireAuth(mux))

	var root http.Handler = public
	if base := s.cfg.BasePath; base != "" {
		outer := http.NewServeMux()
		outer.Handle(base+"/", http.StripPrefix(base, public))
		outer.Handle(base, http.RedirectHandler(base+"/", http.StatusMovedPermanently))
		root = outer
	}

	return recoverPanic(securityHeaders(s.logRequests(s.withTimeout(root))))
}

// spaHandler serves files from fsys. Extensionless paths that are not files
// are client routes and get index.html, with a <base href> for basePath so
// the relative URLs resolve at any depth.
func spaHandler(fsys fs.FS, basePath string, rendered map[string][]byte) http.Handler {
	fileServer := http.FileServerFS(fsys)
	assets := map[string]asset{}
	for p, body := range rendered {
		assets[p] = newAsset(p, body)
	}

	var index *asset
	if b, err := fs.ReadFile(fsys, "index.html"); err != nil {
		slog.Warn("frontend not built; serving API only", "error", err)
	} else {
		a := newAsset("index.html", bytes.Replace(b, []byte("<head>"),
			[]byte(`<head><base href="`+basePath+`/">`), 1))
		index = &a
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if a, ok := assets[p]; ok {
			a.serve(w, r)
			return
		}
		if p != "" && p != "index.html" {
			if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					// Vite emits content-hashed file names under assets/.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		if index == nil || (path.Ext(p) != "" && p != "index.html") {
			http.NotFound(w, r)
			return
		}
		index.serve(w, r)
	})
}
