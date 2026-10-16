package api

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"net/http"
	"strings"
	"time"
)

const maxImageBytes = 2 << 20

// No SVG (can carry script); the type is sniffed from the bytes.
var imageTypes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/webp": true,
	"image/gif":  true,
}

// Only data: URLs; remote ones would mean proxying third parties.
func decodeImageDataURL(s string) ([]byte, string, bool) {
	rest, ok := strings.CutPrefix(s, "data:")
	if !ok {
		return nil, "", false
	}
	header, payload, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(header, ";base64") || base64.StdEncoding.DecodedLen(len(payload)) > maxImageBytes {
		return nil, "", false
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, "", false
	}
	ctype := http.DetectContentType(data)
	if !imageTypes[ctype] {
		return nil, "", false
	}
	return data, ctype, true
}

func (s *Server) handleModelImage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "missing id")
		return
	}
	src, err := s.store.ModelImage(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	data, ctype, ok := decodeImageDataURL(src)
	if !ok {
		writeError(w, http.StatusNotFound, "no image")
		return
	}
	h := fnv.New64a()
	h.Write(data)
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("ETag", fmt.Sprintf(`"%x"`, h.Sum64()))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
