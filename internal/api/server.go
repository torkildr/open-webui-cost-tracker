package api

import (
	"bytes"
	"io/fs"
	"log/slog"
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

// Handler builds the full HTTP handler: API routes plus the embedded SPA,
// mounted under cfg.BasePath.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.handleHealth)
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

	// Static frontend (embedded). Unknown paths fall back to index.html so a
	// single-page app keeps working on refresh.
	if s.web != nil {
		mux.Handle("GET /", spaHandler(s.web, s.cfg.BasePath))
	}

	var root http.Handler = mux
	if base := s.cfg.BasePath; base != "" {
		outer := http.NewServeMux()
		outer.Handle(base+"/", http.StripPrefix(base, mux))
		outer.Handle(base, http.RedirectHandler(base+"/", http.StatusMovedPermanently))
		root = outer
	}

	return recoverPanic(s.logRequests(s.withTimeout(s.authHeader(root))))
}

// spaHandler serves files from fsys, falling back to index.html for any path
// that does not resolve to a file. The frontend is built with relative URLs;
// index.html gets a <base href> for basePath so they resolve at any depth.
//
// Assets that reference basePathToken (e.g. the Open WebUI sidebar script) are
// rendered once at startup; see internal/api/assets.go.
func spaHandler(fsys fs.FS, basePath string) http.Handler {
	fileServer := http.FileServerFS(fsys)
	rendered := renderAssets(fsys, basePath)

	index, err := fs.ReadFile(fsys, "index.html")
	if err != nil {
		slog.Warn("frontend not built; serving API only", "error", err)
		index = nil
	} else {
		index = bytes.Replace(index, []byte("<head>"),
			[]byte(`<head><base href="`+basePath+`/">`), 1)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if body, ok := rendered[p]; ok {
			serveRendered(w, p, body)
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
		if index == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index)
	})
}
