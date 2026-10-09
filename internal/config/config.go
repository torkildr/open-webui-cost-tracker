package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration, sourced entirely from environment
// variables so the binary stays container-friendly.
type Config struct {
	// DatabaseURL is the effective Postgres DSN, assembled from DATABASE_URL
	// and the DATABASE_* variables (see database.go). It contains the password:
	// never log it.
	DatabaseURL string
	ListenAddr  string

	// BasePath is the URL prefix the service is mounted under, e.g. "/cost".
	// Normalized to a leading slash and no trailing slash; empty means root.
	BasePath string

	// AuthHeader is the name of the header injected by the upstream auth
	// proxy (e.g. "X-Forwarded-User" or "X-Auth-Request-Email"). When empty,
	// no header check is performed.
	AuthHeader string
	// AuthHeaderRequired controls whether a missing/empty header is rejected
	// with 401. Defaults to true when AuthHeader is set.
	AuthHeaderRequired bool

	// DefaultTimezone is used for day-bucketed aggregations when the request
	// does not supply an explicit tz query parameter.
	DefaultTimezone string

	QueryTimeout time.Duration
	MaxSeries    int
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:         getenv("LISTEN_ADDR", ":8080"),
		BasePath:           os.Getenv("BASE_PATH"),
		AuthHeader:         os.Getenv("AUTH_HEADER"),
		AuthHeaderRequired: getbool("AUTH_HEADER_REQUIRED", os.Getenv("AUTH_HEADER") != ""),
		DefaultTimezone:    getenv("DEFAULT_TIMEZONE", "UTC"),
		QueryTimeout:       getduration("QUERY_TIMEOUT", 30*time.Second),
		MaxSeries:          getint("MAX_SERIES", 8),
	}

	dsn, err := databaseURL()
	if err != nil {
		return cfg, err
	}
	cfg.DatabaseURL = dsn
	basePath, err := normalizeBasePath(cfg.BasePath)
	if err != nil {
		return cfg, err
	}
	cfg.BasePath = basePath
	if cfg.MaxSeries < 1 {
		cfg.MaxSeries = 1
	}

	return cfg, nil
}

// basePathSegment restricts BASE_PATH to unreserved URL characters, so the
// value is safe to embed in HTML and needs no escaping in routes.
var basePathSegment = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)

func normalizeBasePath(v string) (string, error) {
	v = strings.Trim(strings.TrimSpace(v), "/")
	if v == "" {
		return "", nil
	}
	for _, seg := range strings.Split(v, "/") {
		if !basePathSegment.MatchString(seg) || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid BASE_PATH %q: segments may only contain A-Z a-z 0-9 . _ ~ -", v)
		}
	}
	return "/" + v, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getbool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return fallback
	}
	return b
}

func getint(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return i
}

func getduration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
