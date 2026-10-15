package api

import (
	"bytes"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// basePathToken is a placeholder a static asset may use to reference the
// tracker's mount prefix (D16, e.g. "/cost"). It is substituted once at
// startup, so a single frontend build works under any BASE_PATH.
const basePathToken = "__BASE_PATH__"

// integrationPath is where the Open WebUI integration assets are served, under
// the base path. They are public static files (no auth) and are the rewrite
// target of the reverse proxy; see spec/integration.md.
const integrationPath = "/owui/"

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

// serveRendered writes a pre-rendered asset with its content type. Rendered
// assets depend on BASE_PATH, so they are revalidated rather than cached hard.
func serveRendered(w http.ResponseWriter, name string, body []byte) {
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = "text/plain; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(body)
}
