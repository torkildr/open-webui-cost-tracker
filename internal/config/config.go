package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds runtime configuration, sourced entirely from environment
// variables so the binary stays container-friendly.
type Config struct {
	DatabaseURL string
	ListenAddr  string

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
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		ListenAddr:         getenv("LISTEN_ADDR", ":8080"),
		AuthHeader:         os.Getenv("AUTH_HEADER"),
		AuthHeaderRequired: getbool("AUTH_HEADER_REQUIRED", os.Getenv("AUTH_HEADER") != ""),
		DefaultTimezone:    getenv("DEFAULT_TIMEZONE", "UTC"),
		QueryTimeout:       getduration("QUERY_TIMEOUT", 30*time.Second),
		MaxSeries:          getint("MAX_SERIES", 8),
	}

	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.MaxSeries < 1 {
		cfg.MaxSeries = 1
	}

	return cfg, nil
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
