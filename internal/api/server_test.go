package api

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"owui-cost-tracker/internal/config"
)

const indexHTML = `<!doctype html><html><head><title>t</title></head><body></body></html>`

func webFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":        {Data: []byte(indexHTML)},
		"assets/app-abc.js": {Data: []byte("console.log(1)")},
		"favicon.svg":       {Data: []byte("<svg/>")},
		"assets/sub/x.css":  {Data: []byte("a{}")},
		// Rendered: text asset referencing BASE_PATH.
		"owui/link.js": {Data: []byte(`const BASE = '__BASE_PATH__';`)},
		// Not rendered: under assets/, even though it carries the token.
		"assets/token.js": {Data: []byte(`const BASE = '__BASE_PATH__';`)},
	}
}

// newTestServer builds a handler without a database. Only routes that do not
// touch the store may be exercised.
func newTestServer(cfg config.Config) http.Handler {
	if cfg.QueryTimeout == 0 {
		cfg.QueryTimeout = time.Second
	}
	return NewServer(cfg, nil, webFS()).Handler()
}

func get(t *testing.T, h http.Handler, path string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSPAServesIndexWithBaseHref(t *testing.T) {
	for _, base := range []string{"", "/cost", "/a/b"} {
		h := newTestServer(config.Config{BasePath: base})
		for _, p := range []string{"/", "/models", "/users?period=7d", "/deep/unknown/path", "/assets/", "/index.html"} {
			rec := get(t, h, base+p)
			if rec.Code != http.StatusOK {
				t.Fatalf("base %q GET %s: status %d", base, p, rec.Code)
			}
			body := rec.Body.String()
			if want := `<head><base href="` + base + `/">`; !strings.Contains(body, want) {
				t.Errorf("base %q GET %s: body lacks %q: %s", base, p, want, body)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
				t.Errorf("base %q GET %s: Cache-Control %q, want no-cache", base, p, cc)
			}
		}
	}
}

func TestSPAServesFilesWithCaching(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost"})

	rec := get(t, h, "/cost/assets/app-abc.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("asset: status %d body %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("asset Cache-Control = %q, want immutable", cc)
	}

	rec = get(t, h, "/cost/favicon.svg")
	if rec.Code != http.StatusOK {
		t.Fatalf("favicon: status %d", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "" {
		t.Errorf("non-asset Cache-Control = %q, want none", cc)
	}
}

func TestSPARendersBasePathTokenInAssets(t *testing.T) {
	for _, base := range []string{"", "/cost", "/a/b"} {
		h := newTestServer(config.Config{BasePath: base})
		rec := get(t, h, base+"/owui/link.js")
		if rec.Code != http.StatusOK {
			t.Fatalf("base %q GET /owui/link.js: status %d", base, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
			t.Errorf("base %q: Content-Type %q, want javascript", base, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("base %q: Cache-Control %q, want no-cache", base, cc)
		}
		body := rec.Body.String()
		if strings.Contains(body, "__BASE_PATH__") {
			t.Errorf("base %q: __BASE_PATH__ was not replaced", base)
		}
		if want := `const BASE = '` + base + `/';`; !strings.Contains(body, want) {
			t.Errorf("base %q: body lacks %q", base, want)
		}
	}
}

func TestSPALeavesHashedAssetsUntouched(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost"})
	rec := get(t, h, "/cost/assets/token.js")
	if got, want := rec.Body.String(), `const BASE = '__BASE_PATH__';`; got != want {
		t.Errorf("assets/token.js body = %q, want verbatim %q", got, want)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Errorf("assets/token.js Cache-Control = %q, want immutable", cc)
	}
}

func TestBasePathRouting(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost"})

	rec := get(t, h, "/cost")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/cost/" {
		t.Errorf("GET /cost: %d Location %q, want 301 /cost/", rec.Code, rec.Header().Get("Location"))
	}
	for _, p := range []string{"/", "/models", "/api/meta", "/costly"} {
		if rec := get(t, h, p); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s outside prefix: %d, want 404", p, rec.Code)
		}
	}
	if rec := get(t, h, "/cost/api/meta"); rec.Code != http.StatusOK {
		t.Errorf("GET /cost/api/meta: %d, want 200", rec.Code)
	}
}

func TestUnknownAPIPathIsJSON404(t *testing.T) {
	h := newTestServer(config.Config{})
	rec := get(t, h, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status %d, want 404", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] == "" {
		t.Errorf("body %q is not a JSON error", rec.Body.String())
	}
}

func TestMetaDoesNotOfferChatGrouping(t *testing.T) {
	rec := get(t, newTestServer(config.Config{MaxSeries: 8, DefaultTimezone: "UTC"}), "/api/meta")
	var meta struct {
		GroupBy []string `json:"group_by"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	for _, g := range meta.GroupBy {
		if g == "chat" {
			t.Errorf("group_by %v must not include chat (D18)", meta.GroupBy)
		}
	}
}

func TestBadRequestsDoNotReachStore(t *testing.T) {
	h := newTestServer(config.Config{DefaultTimezone: "UTC"})
	for _, p := range []string{
		"/api/usage?from=nonsense",
		"/api/usage?from=2026-02-01&to=2026-01-01",
		"/api/usage?tz=Mars/Olympus",
		"/api/usage?interval=week",
		"/api/chat-distribution?metric=requests",
		"/api/users?to=nonsense",
	} {
		if rec := get(t, h, p); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s: %d, want 400 (%s)", p, rec.Code, rec.Body.String())
		}
	}
}

func TestMissingFrontendServesAPIOnly(t *testing.T) {
	h := NewServer(config.Config{QueryTimeout: time.Second}, nil, fstest.MapFS{}).Handler()
	if rec := get(t, h, "/"); rec.Code != http.StatusNotFound {
		t.Errorf("GET / without index.html: %d, want 404", rec.Code)
	}
}

func TestAuthHeader(t *testing.T) {
	h := newTestServer(config.Config{AuthHeader: "X-User", AuthHeaderRequired: true})
	if rec := get(t, h, "/api/meta"); rec.Code != http.StatusUnauthorized {
		t.Errorf("without header: %d, want 401", rec.Code)
	}
	if rec := get(t, h, "/api/meta", "X-User", "alice@example.test"); rec.Code != http.StatusOK {
		t.Errorf("with header: %d, want 200", rec.Code)
	}

	optional := newTestServer(config.Config{AuthHeader: "X-User", AuthHeaderRequired: false})
	if rec := get(t, optional, "/api/meta"); rec.Code != http.StatusOK {
		t.Errorf("optional header missing: %d, want 200", rec.Code)
	}
}

func TestAuthHeaderExemptsPublicIntegrationAssets(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost", AuthHeader: "X-User", AuthHeaderRequired: true})

	// The Open WebUI integration script is public; see spec/integration.md.
	if rec := get(t, h, "/cost/owui/link.js"); rec.Code != http.StatusOK {
		t.Errorf("integration asset without header: %d, want 200", rec.Code)
	}
	// The dashboard and its assets are not.
	if rec := get(t, h, "/cost/api/meta"); rec.Code != http.StatusUnauthorized {
		t.Errorf("api without header: %d, want 401", rec.Code)
	}
	if rec := get(t, h, "/cost/assets/app-abc.js"); rec.Code != http.StatusUnauthorized {
		t.Errorf("app asset without header: %d, want 401", rec.Code)
	}
	// A path that merely starts with the public prefix must not reach an
	// authenticated endpoint.
	if rec := get(t, h, "/cost/owui/../api/meta"); rec.Code == http.StatusOK {
		t.Errorf("traversal served /api/meta without header: %d", rec.Code)
	}
}

func TestPublicIntegrationRouteServesOnlyKnownFiles(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost", AuthHeader: "X-User", AuthHeaderRequired: true})
	for _, p := range []string{
		"/cost/owui/nope.js",
		"/cost/owui/nope",
		"/cost/owui/index.html",
		"/cost/owui/x/y",
		"/cost/owui/",
		"/cost/owui",
		"/cost/owui/..%2Fapi%2Fmeta",
		"/cost/owui%2F..%2Fapi%2Fmeta",
		"/cost/owui/%2e%2e/index.html",
		"/cost/owui/../api/meta",
		"/cost/owui/./link.js",
		"/cost/OWUI/link.js",
	} {
		rec := get(t, h, p)
		if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "<base href") {
			t.Errorf("GET %s without header: %d %q", p, rec.Code, rec.Body.String())
		}
	}
	if rec := get(t, h, "/cost/owui/nope.js"); rec.Code != http.StatusNotFound {
		t.Errorf("unknown integration file: %d, want 404", rec.Code)
	}
}

func TestMissingFilesAreNotFound(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost"})
	for _, p := range []string{"/cost/assets/missing.js", "/cost/favicon.png", "/cost/robots.txt"} {
		if rec := get(t, h, p); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", p, rec.Code)
		}
	}
}

func TestInMemoryAssetsRevalidate(t *testing.T) {
	h := newTestServer(config.Config{BasePath: "/cost"})
	for _, p := range []string{"/cost/owui/link.js", "/cost/", "/cost/models"} {
		rec := get(t, h, p)
		etag := rec.Header().Get("ETag")
		if rec.Code != http.StatusOK || etag == "" {
			t.Fatalf("GET %s: %d, ETag %q", p, rec.Code, etag)
		}
		if rec := get(t, h, p, "If-None-Match", etag); rec.Code != http.StatusNotModified {
			t.Errorf("GET %s with If-None-Match: %d, want 304", p, rec.Code)
		}
	}
}

func TestSecurityHeaders(t *testing.T) {
	h := newTestServer(config.Config{AuthHeader: "X-User", AuthHeaderRequired: true})
	for _, p := range []string{"/owui/link.js", "/api/meta", "/assets/app-abc.js"} {
		rec := get(t, h, p)
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET %s: X-Content-Type-Options %q", p, got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
			t.Errorf("GET %s: Content-Security-Policy %q", p, got)
		}
	}
}

// captureLogs redirects the default slog logger for the duration of a test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestAccessLogRecordsStatusAndUser(t *testing.T) {
	logs := captureLogs(t)
	h := newTestServer(config.Config{AuthHeader: "X-User", AuthHeaderRequired: false})

	get(t, h, "/api/nope", "X-User", "bob")

	var entry struct {
		Msg    string `json:"msg"`
		Status int    `json:"status"`
		Path   string `json:"path"`
		User   string `json:"user"`
	}
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		if err := json.Unmarshal([]byte(line), &entry); err == nil && entry.Msg == "request" {
			break
		}
	}
	if entry.Status != http.StatusNotFound || entry.Path != "/api/nope" || entry.User != "bob" {
		t.Errorf("access log = %+v, want status 404, path /api/nope, user bob", entry)
	}
}

func TestRecoverPanic(t *testing.T) {
	captureLogs(t)
	h := recoverPanic(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := get(t, h, "/")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"error"`) {
		t.Errorf("got %d %q, want 500 JSON error", rec.Code, rec.Body.String())
	}
}

func TestAccessLogSkipsHealthyProbes(t *testing.T) {
	logs := captureLogs(t)
	s := NewServer(config.Config{BasePath: "/cost"}, nil, nil)
	status := http.StatusOK
	h := s.logRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(status) }))

	get(t, h, "/cost/api/health")
	if logs.Len() != 0 {
		t.Errorf("healthy probe was logged: %s", logs)
	}
	status = http.StatusServiceUnavailable
	get(t, h, "/cost/api/health")
	if !strings.Contains(logs.String(), `"status":503`) {
		t.Errorf("failed probe not logged: %q", logs)
	}
}

func TestMeWithoutIdentityDoesNotReachStore(t *testing.T) {
	for _, cfg := range []config.Config{
		{},
		{AuthHeader: "X-Email", AuthHeaderRequired: false},
	} {
		rec := get(t, newTestServer(cfg), "/api/me")
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"identity":null,"scope":"all","user":null}` {
			t.Errorf("%+v: %d %s", cfg, rec.Code, rec.Body.String())
		}
	}
}

// A missing identity must pass the scope middleware untouched (no store use),
// so invalid requests still fail with 400 before any query runs.
func TestScopeMiddlewarePassesWithoutIdentity(t *testing.T) {
	h := newTestServer(config.Config{AuthHeader: "X-User", AuthHeaderRequired: false, DefaultTimezone: "UTC"})
	for _, p := range []string{
		"/api/usage?from=nonsense",
		"/api/summary?tz=Mars/Olympus",
		"/api/models?to=nonsense",
		"/api/users?to=nonsense",
		"/api/chat-distribution?metric=requests",
	} {
		if rec := get(t, h, p); rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s: %d, want 400 (%s)", p, rec.Code, rec.Body.String())
		}
	}
}
