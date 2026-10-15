package api

import (
	"context"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"
)

// user returns the identity injected by the auth proxy, if configured.
func (s *Server) user(r *http.Request) string {
	if s.cfg.AuthHeader == "" {
		return ""
	}
	return r.Header.Get(s.cfg.AuthHeader)
}

// authExempt reports whether a path may be served without an identity: the
// health probe and the public Open WebUI integration assets. Neither reveals
// anything sensitive (up/down; an inert script). Unclean paths are not exempt,
// so a crafted traversal path cannot match a public prefix before the mux
// normalizes (and redirects) it.
func (s *Server) authExempt(p string) bool {
	if p != path.Clean(p) {
		return false
	}
	return p == s.cfg.BasePath+"/api/health" ||
		strings.HasPrefix(p, s.cfg.BasePath+integrationPath)
}

// authHeader enforces the presence of the upstream auth proxy header, except
// for the exempt paths above. When no header is configured the middleware is a
// no-op (rely on network isolation).
func (s *Server) authHeader(next http.Handler) http.Handler {
	if s.cfg.AuthHeader == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.user(r) == "" && s.cfg.AuthHeaderRequired && !s.authExempt(r.URL.Path) {
			writeError(w, http.StatusUnauthorized, "missing auth header "+s.cfg.AuthHeader)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// withTimeout bounds every request's DB work.
func (s *Server) withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), s.cfg.QueryTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// statusRecorder captures the response code for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// logRequests writes an access log line per request. Successful health
// probes (every 30s from the container healthcheck) are not logged.
func (s *Server) logRequests(next http.Handler) http.Handler {
	health := s.cfg.BasePath + "/api/health"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == health && rec.status == http.StatusOK {
			return
		}
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start).Round(time.Millisecond).String(),
			"user", s.user(r),
		)
	})
}

func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic", "error", rec, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
