package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

// basePathToken is a placeholder a static asset may use to reference the
// tracker's mount prefix (D16, e.g. "/cost"). It is substituted once at
// startup, so a single frontend build works under any BASE_PATH.
const basePathToken = "__BASE_PATH__"

// integrationDir holds the Open WebUI integration assets. They are served
// without auth at {BASE_PATH}/owui/{name} and are the rewrite target of the
// reverse proxy; see spec/integration.md.
const integrationDir = "owui"

// templatedExts are the asset types that may carry basePathToken. Only text
// assets are read during rendering; everything else (and Vite's content-hashed
// assets/ tree) is streamed by the file server untouched.
var templatedExts = map[string]bool{
	".css": true, ".html": true, ".js": true, ".json": true, ".map": true,
	".mjs": true, ".svg": true, ".txt": true, ".webmanifest": true, ".xml": true,
}

// renderAssets returns the text assets of fsys that reference basePathToken,
// keyed by path, with the token replaced by basePath. Rendering happens once,
// at startup, so requests never read or rewrite assets and path traversal is
// impossible: the request handler only ever looks up precomputed keys.
func renderAssets(fsys fs.FS, basePath string) map[string][]byte {
	token := []byte(basePathToken)
	rendered := map[string][]byte{}

	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p == "assets" {
				return fs.SkipDir // Vite output: content-hashed and immutable
			}
			return nil
		}
		if !templatedExts[strings.ToLower(path.Ext(p))] {
			return nil
		}
		if p == "index.html" {
			// Handled by spaHandler, which also injects <base href>.
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil || !bytes.Contains(b, token) {
			return nil
		}
		rendered[p] = bytes.ReplaceAll(b, token, []byte(basePath+"/"))
		return nil
	})

	return rendered
}

// asset is an in-memory file served with an ETag.
type asset struct {
	name string
	body []byte
	etag string
}

func newAsset(name string, body []byte) asset {
	sum := sha256.Sum256(body)
	return asset{name: name, body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
}

// serve revalidates rather than caches hard: the body may depend on BASE_PATH.
func (a asset) serve(w http.ResponseWriter, r *http.Request) {
	ct := mime.TypeByExtension(path.Ext(a.name))
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", a.etag)
	http.ServeContent(w, r, a.name, time.Time{}, bytes.NewReader(a.body))
}

// integrationAssets returns the files directly under integrationDir by name.
func integrationAssets(fsys fs.FS, rendered map[string][]byte) map[string]asset {
	out := map[string]asset{}
	entries, err := fs.ReadDir(fsys, integrationDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		p := integrationDir + "/" + e.Name()
		body, ok := rendered[p]
		if !ok {
			if body, err = fs.ReadFile(fsys, p); err != nil {
				continue
			}
		}
		out[e.Name()] = newAsset(p, body)
	}
	return out
}

// integrationHandler is public, so it serves only known files: no fallback.
func integrationHandler(assets map[string]asset) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := assets[r.PathValue("name")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		a.serve(w, r)
	})
}
