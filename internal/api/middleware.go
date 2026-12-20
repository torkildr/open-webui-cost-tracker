package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

func (s *Server) user(r *http.Request) string {
	if s.cfg.AuthHeader == "" {
		return ""
	}
	return r.Header.Get(s.cfg.AuthHeader)
}

// scope is the per-request authorization: userID restricts the caller to self;
// an empty userID means the caller may choose any user.
type scope struct{ userID string }

type scopeKey struct{}

func scopeFrom(r *http.Request) scope {
	sc, _ := r.Context().Value(scopeKey{}).(scope)
	return sc
}

// resolveScope maps the authenticated identity to an Open WebUI user and
// grants all-user scope only to members of the Open WebUI "cost" group.
func (s *Server) resolveScope(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		identity := strings.TrimSpace(s.user(r))
		if identity == "" {
			next.ServeHTTP(w, r)
			return
		}
		u, err := s.store.UserByIdentity(r.Context(), identity)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if u == nil {
			writeError(w, http.StatusForbidden, "no Open WebUI user matches the authenticated identity")
			return
		}
		canViewAll, err := s.store.CanViewAllUsers(r.Context(), u.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		userID := u.ID
		if canViewAll {
			userID = ""
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), scopeKey{}, scope{userID: userID})))
	})
}

// No-op without AUTH_HEADER: relies on network isolation.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	if s.cfg.AuthHeader == "" || !s.cfg.AuthHeaderRequired {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.user(r) == "" {
			writeError(w, http.StatusUnauthorized, "missing auth header "+s.cfg.AuthHeader)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// frame-ancestors 'self' permits Open WebUI's same-origin inline view.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withTimeout(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), s.cfg.QueryTimeout)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Successful health probes are not logged.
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
