package api

import (
	"io/fs"
	"net/http"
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

// Handler builds the full HTTP handler: API routes plus the embedded SPA.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/meta", s.handleMeta)
	mux.HandleFunc("GET /api/summary", s.handleSummary)
	mux.HandleFunc("GET /api/usage", s.handleUsage)
	mux.HandleFunc("GET /api/models", s.handleModels)

	// Static frontend (embedded). Unknown paths fall back to index.html so a
	// single-page app keeps working on refresh.
	if s.web != nil {
		mux.Handle("GET /", spaHandler(s.web))
	}

	return recoverPanic(s.logRequests(s.withTimeout(s.authHeader(mux))))
}

// spaHandler serves files from fsys, falling back to index.html for any path
// that does not resolve to a file.
func spaHandler(fsys fs.FS) http.Handler {
	fileServer := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(fsys, p); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}
