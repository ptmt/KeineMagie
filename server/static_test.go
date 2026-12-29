package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicWebAssetsOnly(t *testing.T) {
	h := authHandler(t)
	for _, path := range []string{"/", "/translator-selection.mjs", "/coach-camera.mjs", "/coach-presentation.mjs", "/coach-activity.mjs", "/bootstrap.js", "/app.mjs", "/core.mjs", "/styles.css", "/favicon.svg", "/apple-touch-icon.png", "/apple-sign-in-de.png"} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s: %d", path, w.Code)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("missing CSP")
		}
		// The header is the only policy; index.html deliberately has no meta copy.
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "media-src 'self' blob:") {
			t.Fatal("CSP blocks private blob audio playback")
		}
		etag := w.Header().Get("ETag")
		if etag == "" || w.Header().Get("Cache-Control") != "private, no-cache" {
			t.Fatalf("%s: not revalidatable: %q %q", path, etag, w.Header().Get("Cache-Control"))
		}
		// The CDN weakens the tag when it compresses.
		for _, tag := range []string{etag, "W/" + etag} {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("If-None-Match", tag)
			c := httptest.NewRecorder()
			h.ServeHTTP(c, r)
			if c.Code != 304 || c.Body.Len() != 0 || c.Header().Get("Content-Security-Policy") == "" {
				t.Fatalf("%s %s: %d", path, tag, c.Code)
			}
		}
		r = httptest.NewRequest("GET", path, nil)
		r.Header.Set("If-None-Match", `"stale"`)
		c := httptest.NewRecorder()
		h.ServeHTTP(c, r)
		if c.Code != 200 || c.Body.String() != w.Body.String() {
			t.Fatalf("%s: stale copy not replaced: %d", path, c.Code)
		}
	}
	for _, path := range []string{"/.env", "/tests/core.test.mjs", "/server/auth.go", "/data/auth.json", "/../server/.env"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Header().Get("ETag") != "" || w.Header().Get("Cache-Control") == "private, no-cache" {
			t.Fatalf("cacheable error %s", path)
		}
		if w.Code == 200 {
			t.Fatalf("source exposed %s", path)
		}
	}
}
