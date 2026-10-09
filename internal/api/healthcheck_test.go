package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"owui-cost-tracker/internal/config"
)

func TestHealthURL(t *testing.T) {
	tests := []struct{ addr, base, want string }{
		{":8080", "", "http://127.0.0.1:8080/api/health"},
		{"0.0.0.0:9000", "/cost", "http://127.0.0.1:9000/cost/api/health"},
		{"[::]:8080", "", "http://[::1]:8080/api/health"},
		{"10.0.0.5:8080", "/a/b", "http://10.0.0.5:8080/a/b/api/health"},
		{"localhost:8080", "", "http://localhost:8080/api/health"},
	}
	for _, tt := range tests {
		got, err := HealthURL(tt.addr, tt.base)
		if err != nil || got != tt.want {
			t.Errorf("HealthURL(%q, %q) = %q, %v; want %q", tt.addr, tt.base, got, err, tt.want)
		}
	}
	if _, err := HealthURL("8080", ""); err == nil {
		t.Error("HealthURL(8080) should fail without a colon")
	}
}

func TestProbe(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
	defer srv.Close()
	ctx := context.Background()

	if err := Probe(ctx, srv.URL); err != nil {
		t.Errorf("200: %v", err)
	}
	status = http.StatusServiceUnavailable
	if err := Probe(ctx, srv.URL); err == nil {
		t.Error("503 should be unhealthy")
	}
	srv.Close()
	if err := Probe(ctx, srv.URL); err == nil {
		t.Error("unreachable server should be unhealthy")
	}
}

func TestHealthIsExemptFromAuth(t *testing.T) {
	captureLogs(t)
	h := newTestServer(config.Config{BasePath: "/cost", AuthHeader: "X-User", AuthHeaderRequired: true})

	// The nil test store makes the handler itself fail; what matters is that
	// the request got past the auth check.
	if rec := get(t, h, "/cost/api/health"); rec.Code == http.StatusUnauthorized {
		t.Error("health must not require the auth header")
	}
	for _, p := range []string{"/cost/api/meta", "/cost/api/health/x", "/cost/models"} {
		if rec := get(t, h, p); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without header: %d, want 401", p, rec.Code)
		}
	}
}
