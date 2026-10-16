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

// basePathToken is replaced with BASE_PATH+"/" in text assets at startup (D16).
const basePathToken = "__BASE_PATH__"

// integrationDir is served without auth; see spec/integration.md.
const integrationDir = "owui"

var templatedExts = map[string]bool{
	".css": true, ".html": true, ".js": true, ".json": true, ".map": true,
	".mjs": true, ".svg": true, ".txt": true, ".webmanifest": true, ".xml": true,
}

// renderAssets runs once at startup; requests only look up its keys, so no path traversal.
func renderAssets(fsys fs.FS, basePath string) map[string][]byte {
	token := []byte(basePathToken)
	rendered := map[string][]byte{}

	_ = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p == "assets" {
				return fs.SkipDir // content-hashed by Vite
			}
			return nil
		}
		if !templatedExts[strings.ToLower(path.Ext(p))] {
			return nil
		}
		if p == "index.html" {
			// spaHandler injects <base href>.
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

type asset struct {
	name string
	body []byte
	etag string
}

func newAsset(name string, body []byte) asset {
	sum := sha256.Sum256(body)
	return asset{name: name, body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
}

// no-cache: the body may depend on BASE_PATH.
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

// Public, so only known files: no fallback.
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
