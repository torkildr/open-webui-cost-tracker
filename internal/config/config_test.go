package config

import (
	"testing"
	"time"
)

func TestNormalizeBasePath(t *testing.T) {
	valid := map[string]string{
		"":             "",
		"/":            "",
		"  ":           "",
		"cost":         "/cost",
		"/cost":        "/cost",
		"/cost/":       "/cost",
		"//cost//":     "/cost",
		"/a/b-c/d_e.f": "/a/b-c/d_e.f",
		"/~user":       "/~user",
	}
	for in, want := range valid {
		got, err := normalizeBasePath(in)
		if err != nil || got != want {
			t.Errorf("normalizeBasePath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	for _, in := range []string{"/a b", "/../x", "/a/./b", "/a//b", "/ok/<x>", `/x"y`, "/a?b", "/a#b", "/é"} {
		if got, err := normalizeBasePath(in); err == nil {
			t.Errorf("normalizeBasePath(%q) = %q, want error", in, got)
		}
	}
}

func TestLoad(t *testing.T) {
	t.Run("requires a database", func(t *testing.T) {
		setDBEnv(t, nil)
		if _, err := Load(); err == nil {
			t.Fatal("want error")
		}
	})

	t.Run("defaults", func(t *testing.T) {
		setDBEnv(t, map[string]string{"DATABASE_URL": "postgres://x"})
		for _, k := range []string{"LISTEN_ADDR", "BASE_PATH", "AUTH_HEADER", "AUTH_HEADER_REQUIRED", "DEFAULT_TIMEZONE", "QUERY_TIMEOUT", "MAX_SERIES"} {
			t.Setenv(k, "")
		}
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.ListenAddr != ":8080" || cfg.BasePath != "" || cfg.AuthHeaderRequired ||
			cfg.DefaultTimezone != "UTC" || cfg.QueryTimeout != 30*time.Second || cfg.MaxSeries != 8 {
			t.Errorf("unexpected defaults: %+v", cfg)
		}
	})

	t.Run("auth header implies required", func(t *testing.T) {
		setDBEnv(t, map[string]string{"DATABASE_URL": "postgres://x"})
		t.Setenv("AUTH_HEADER", "X-User")
		t.Setenv("AUTH_HEADER_REQUIRED", "")
		cfg, _ := Load()
		if !cfg.AuthHeaderRequired {
			t.Error("AuthHeaderRequired should default to true when AUTH_HEADER is set")
		}
	})

	t.Run("invalid optional values fall back", func(t *testing.T) {
		setDBEnv(t, map[string]string{"DATABASE_URL": "postgres://x"})
		t.Setenv("QUERY_TIMEOUT", "soon")
		t.Setenv("MAX_SERIES", "many")
		t.Setenv("AUTH_HEADER_REQUIRED", "maybe")
		t.Setenv("AUTH_HEADER", "")
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.QueryTimeout != 30*time.Second || cfg.MaxSeries != 8 || cfg.AuthHeaderRequired {
			t.Errorf("fallbacks not applied: %+v", cfg)
		}
	})

	t.Run("max series floor", func(t *testing.T) {
		setDBEnv(t, map[string]string{"DATABASE_URL": "postgres://x"})
		t.Setenv("MAX_SERIES", "0")
		cfg, _ := Load()
		if cfg.MaxSeries != 1 {
			t.Errorf("MaxSeries = %d, want 1", cfg.MaxSeries)
		}
	})

	t.Run("invalid base path is fatal", func(t *testing.T) {
		setDBEnv(t, map[string]string{"DATABASE_URL": "postgres://x"})
		t.Setenv("BASE_PATH", "/../etc")
		if _, err := Load(); err == nil {
			t.Fatal("want error")
		}
	})
}
