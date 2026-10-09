package api

import "testing"

const pngDataURL = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

func TestDecodeImageDataURL(t *testing.T) {
	data, ctype, ok := decodeImageDataURL(pngDataURL)
	if !ok || ctype != "image/png" || len(data) == 0 {
		t.Fatalf("PNG: %q, %v", ctype, ok)
	}
	// The declared type is ignored; the bytes decide.
	if _, ctype, ok := decodeImageDataURL("data:image/webp;base64," + pngDataURL[len("data:image/png;base64,"):]); !ok || ctype != "image/png" {
		t.Errorf("mislabelled PNG: %q, %v; want image/png", ctype, ok)
	}

	for _, in := range []string{
		"",
		"https://example.test/a.png",
		"/static/favicon.png",
		"data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLz4=",
		"data:image/png,rawbytes",
		"data:image/png;base64,!!!",
		"data:text/html;base64,PGh0bWw+PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==",
	} {
		if _, ctype, ok := decodeImageDataURL(in); ok {
			t.Errorf("decodeImageDataURL(%.40q) accepted as %s", in, ctype)
		}
	}
}
