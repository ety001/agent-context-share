package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ety001/agent-context-share/internal/httpx"
	"github.com/ety001/agent-context-share/internal/store"
	"github.com/ety001/agent-context-share/internal/web"
)

// routeDist is a synthetic build output for the route-family policy test: an
// index.html plus one hashed asset, so every frontend-facing route family
// answers 200 regardless of whether the real frontend was built.
func routeDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html":           {Data: []byte("<!doctype html><html><head><title>Agent Context Share</title></head><body><div id=\"root\"></div></body></html>")},
		"assets/app-abc123.js": {Data: []byte("console.log('app')")},
		".gitkeep":             {Data: []byte("")},
	}
}

// routeFamilyHandler mirrors the api.New wiring but injects the synthetic
// build, so the route families (SPA index and fallback, /share/{id},
// /api/*, /assets/*, health probes) can be checked hermetically for their
// response policy without depending on the state of the real embedded
// web/dist.
func routeFamilyHandler(st ShareStore) http.Handler {
	a := &api{cfg: testConfig(), db: st, log: discardLogger()}
	a.hashIP = func(ip string) string { return httpx.HashIP(a.cfg.IPHashKey, ip) }
	a.web = web.NewFromFS(routeDist(), "")
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", a.health)
	mux.HandleFunc("/api/site", a.site)
	mux.HandleFunc("/api/shares", a.sharesCollection)
	mux.HandleFunc("/api/shares/{id}", a.sharesItem)
	mux.HandleFunc("/share/{id}", a.sharePage)
	mux.HandleFunc("/api/", apiNotFound)
	mux.Handle("/assets/", a.web.Assets())
	mux.Handle("/", a.web)
	return httpx.SecurityHeaders(a.cfg.GAID, a.cfg.HSTS)(mux)
}

// scriptSrcDirective returns the value of the CSP script-src directive.
func scriptSrcDirective(csp string) string {
	for _, part := range strings.Split(csp, ";") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(part), "script-src "); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// TestRouteFamiliesCacheAndCSP walks the route families and pins the
// response policy contract on each: entry HTML is no-cache, the share page
// and API answers are no-store, hashed assets stay immutable - all with
// no-transform so CDN edges never rewrite bodies (that is what keeps
// Cloudflare from injecting its JavaScript Detections inline script the CSP
// forbids) - and the CSP always admits the edge-injected Web Analytics
// beacon without ever allowing inline scripts.
func TestRouteFamiliesCacheAndCSP(t *testing.T) {
	st := &getStore{
		share: store.Share{ID: "k3X9mQ2a", Title: "cache policy", Content: "hello"},
	}
	h := routeFamilyHandler(st)

	cases := []struct {
		target     string
		wantStatus int
		wantCache  string
	}{
		{"/", http.StatusOK, httpx.CacheControlNoCache},
		{"/some/client/route", http.StatusOK, httpx.CacheControlNoCache},
		{"/share/k3X9mQ2a", http.StatusOK, httpx.CacheControlNoStore},
		{"/api/shares/k3X9mQ2a", http.StatusOK, httpx.CacheControlNoStore},
		{"/api/site", http.StatusOK, httpx.CacheControlNoStore},
		{"/healthz", http.StatusOK, httpx.CacheControlNoStore},
		{"/assets/app-abc123.js", http.StatusOK, httpx.CacheControlImmutable},
		// Error answers on the API prefix use the same never-cache policy.
		{"/api/shares", http.StatusMethodNotAllowed, httpx.CacheControlNoStore},
		{"/api/unknown", http.StatusNotFound, httpx.CacheControlNoStore},
	}
	for _, tc := range cases {
		t.Run(tc.target, func(t *testing.T) {
			rec := do(t, h, http.MethodGet, tc.target)
			if rec.Code != tc.wantStatus {
				t.Fatalf("GET %s: status = %d, want %d", tc.target, rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Cache-Control"); got != tc.wantCache {
				t.Fatalf("GET %s: Cache-Control = %q, want %q", tc.target, got, tc.wantCache)
			}
			csp := rec.Header().Get("Content-Security-Policy")
			if csp == "" {
				t.Fatalf("GET %s: Content-Security-Policy header missing", tc.target)
			}
			if !strings.Contains(csp, "https://static.cloudflareinsights.com") ||
				!strings.Contains(csp, "https://cloudflareinsights.com") {
				t.Fatalf("GET %s: CSP does not admit the Web Analytics beacon: %q", tc.target, csp)
			}
			scriptSrc := scriptSrcDirective(csp)
			if scriptSrc == "" {
				t.Fatalf("GET %s: script-src directive missing: %q", tc.target, csp)
			}
			if strings.Contains(scriptSrc, "'unsafe-inline'") || strings.Contains(scriptSrc, "'strict-dynamic'") {
				t.Fatalf("GET %s: script-src allows inline scripts: %q", tc.target, scriptSrc)
			}
		})
	}
}

// TestRouteFamiliesCSPOnPOST pins the policy on a state-changing request
// too: a POST with a store failure answers 503 through the same middleware
// stack, so its error body is also never cached or rewritten.
func TestRouteFamiliesCSPOnPOST(t *testing.T) {
	// A missing store answers 503 for the create request (the nil-db path),
	// while /share/{id} still renders the generic page - both through the
	// same middleware stack.
	h := routeFamilyHandler(nil)

	req := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader("# hi\nbody"))
	req.Header.Set("Content-Type", "text/markdown")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != httpx.CacheControlNoStore {
		t.Errorf("Cache-Control = %q, want %q", got, httpx.CacheControlNoStore)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "https://static.cloudflareinsights.com") {
		t.Errorf("CSP does not admit the Web Analytics beacon: %q", csp)
	}
}
