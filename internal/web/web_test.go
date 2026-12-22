package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// testDist is a synthetic frontend build: index.html, one hashed asset and
// one root-level file (favicon).
func testDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><html><body><div id=\"root\"></div><script type=\"module\" src=\"/assets/app-abc123.js\"></script></body></html>")},
		"assets/app-abc123.js": {Data: []byte("console.log('app')")},
		"favicon.svg":          {Data: []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")},
		".gitkeep":             {Data: []byte("")},
	}
}

func get(t *testing.T, h http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestSPAServesIndexWithHTMLCachePolicy(t *testing.T) {
	h := newHandler(testDist(), "")
	for _, path := range []string{"/", "/share/abcd1234", "/some/unknown/path"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status = %d, want 200", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("GET %s: content type = %q", path, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-cache, no-transform" {
			t.Fatalf("GET %s: cache control = %q, want no-cache, no-transform", path, cc)
		}
		body, _ := io.ReadAll(rec.Body)
		if !strings.Contains(string(body), "id=\"root\"") {
			t.Fatalf("GET %s: body does not contain the SPA root", path)
		}
	}
}

func TestSPAServesRootFiles(t *testing.T) {
	h := newHandler(testDist(), "")
	rec := get(t, h, "/favicon.svg")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/svg+xml" {
		t.Fatalf("content type = %q, want image/svg+xml", ct)
	}
}

func TestSPASkipsIndexAndAssets(t *testing.T) {
	h := newHandler(testDist(), "")
	// index.html is served by the SPA fallback itself, not the root file
	// path; both spellings must answer with the entry page, not a duplicate
	// write path.
	rec := get(t, h, "/index.html")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestSPAMissingBuildReturns503(t *testing.T) {
	h := newHandler(fstest.MapFS{".gitkeep": {Data: []byte("")}}, "")
	rec := get(t, h, "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestSPARejectsNonGet(t *testing.T) {
	h := newHandler(testDist(), "")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/share/abcd1234", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("allow = %q, want GET", allow)
	}
}

func TestAssetsImmutableCache(t *testing.T) {
	h := newHandler(testDist(), "").Assets()
	rec := get(t, h, "/assets/app-abc123.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable, no-transform" {
		t.Fatalf("cache control = %q", cc)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/javascript; charset=utf-8" {
		t.Fatalf("content type = %q", ct)
	}
	if body := rec.Body.String(); body != "console.log('app')" {
		t.Fatalf("body = %q", body)
	}
}

func TestAssetsUnknownNameIs404(t *testing.T) {
	h := newHandler(testDist(), "").Assets()
	for _, target := range []string{"/assets/missing.js", "/assets/", "/assets/../index.html"} {
		rec := get(t, h, target)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s: status = %d, want 404", target, rec.Code)
		}
	}
}

func TestGAEnabledBootstrap(t *testing.T) {
	h := newHandler(testDist(), "G-TESTID")
	rec := get(t, http.HandlerFunc(h.GA), "/ga.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/javascript; charset=utf-8" {
		t.Fatalf("content type = %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "gtag('config', 'G-TESTID')") {
		t.Fatalf("bootstrap does not contain the configured ID: %s", body)
	}
	if !strings.Contains(body, "https://www.googletagmanager.com/gtag/js?id=G-TESTID") {
		t.Fatalf("bootstrap does not load the gtag script: %s", body)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache, no-transform" {
		t.Fatalf("cache control = %q, want no-cache, no-transform", cc)
	}
}

func TestGADisabledIsNoop(t *testing.T) {
	h := newHandler(testDist(), "")
	rec := get(t, h, "/ga.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "googletagmanager") || strings.Contains(body, "config(") {
		t.Fatalf("disabled analytics must be a no-op script, got: %s", body)
	}
}

func TestNewReadsEmbeddedDist(t *testing.T) {
	// The repository embed always contains web/dist/.gitkeep, so New must
	// not panic even without a built frontend, and /ga.js works in both
	// states. (The degraded SPA behavior is asserted hermetically by
	// TestSPAMissingBuildReturns503; here the dist may or may not contain a
	// real index.html depending on whether the frontend was built.)
	h := New("")
	if h == nil {
		t.Fatal("New returned nil")
	}
	rec := get(t, http.HandlerFunc(h.GA), "/ga.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("ga.js status = %d, want 200", rec.Code)
	}
}
