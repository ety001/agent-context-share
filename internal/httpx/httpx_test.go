package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// loopbackProxies mirrors the default trusted proxy list.
func loopbackProxies() []*net.IPNet {
	_, v4, _ := net.ParseCIDR("127.0.0.0/8")
	_, v6, _ := net.ParseCIDR("::1/128")
	return []*net.IPNet{v4, v6}
}

// discardLogger returns a logger that throws everything away.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

// cspDirective returns the value of one CSP directive (the text between the
// directive name and the next semicolon).
func cspDirective(csp, name string) string {
	for _, part := range strings.Split(csp, ";") {
		part = strings.TrimSpace(part)
		if value, ok := strings.CutPrefix(part, name+" "); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func TestSecurityHeadersWithoutGA(t *testing.T) {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h = SecurityHeaders("", false)(h)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	checks := map[string]string{
		"Content-Security-Policy":      "",
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Referrer-Policy":              "strict-origin-when-cross-origin",
		"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for name, want := range checks {
		got := rec.Header().Get(name)
		if got == "" {
			t.Errorf("header %s is missing", name)
			continue
		}
		if want != "" && got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}

	csp := rec.Header().Get("Content-Security-Policy")
	for _, banned := range []string{"googletagmanager", "google-analytics"} {
		if strings.Contains(csp, banned) {
			t.Errorf("CSP contains %s while GA is disabled: %q", banned, csp)
		}
	}
	// The Cloudflare Web Analytics beacon is injected by the CDN edge
	// regardless of the service's own GA configuration, so its domains must
	// be allowed in both GA modes.
	if got := cspDirective(csp, "script-src"); !strings.Contains(got, "https://static.cloudflareinsights.com") {
		t.Errorf("script-src does not allow the Web Analytics beacon: %q", got)
	}
	if got := cspDirective(csp, "connect-src"); !strings.Contains(got, "https://cloudflareinsights.com") {
		t.Errorf("connect-src does not allow the beacon report endpoint: %q", got)
	}
	if rec.Header().Get("Strict-Transport-Security") != "" {
		t.Error("HSTS emitted for a non-https deployment")
	}
}

func TestSecurityHeadersWithGA(t *testing.T) {
	var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h = SecurityHeaders("G-TESTID", true)(h)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{
		"https://www.googletagmanager.com",
		"https://www.google-analytics.com",
		"https://region1.google-analytics.com",
		"https://stats.g.doubleclick.net",
		"https://static.cloudflareinsights.com",
		"https://cloudflareinsights.com",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP does not contain %s: %q", want, csp)
		}
	}
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Errorf("HSTS = %q", got)
	}
}

// TestCSPScriptSrcNeverAllowsInlineScript pins the security baseline: the
// service ships no inline scripts, so script-src must never contain
// 'unsafe-inline' (or 'strict-dynamic', which would defeat the source
// allowlist) regardless of the analytics configuration. style-src keeps its
// 'unsafe-inline' for syntax-highlighting spans and is out of scope here.
func TestCSPScriptSrcNeverAllowsInlineScript(t *testing.T) {
	for _, gaID := range []string{"", "G-TESTID"} {
		var h http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		chain := SecurityHeaders(gaID, false)(h)
		rec := httptest.NewRecorder()
		chain.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

		scriptSrc := cspDirective(rec.Header().Get("Content-Security-Policy"), "script-src")
		if scriptSrc == "" {
			t.Fatalf("gaID %q: script-src directive missing", gaID)
		}
		for _, banned := range []string{"'unsafe-inline'", "'strict-dynamic'", "'nonce-", "'sha256-"} {
			if strings.Contains(scriptSrc, banned) {
				t.Errorf("gaID %q: script-src contains %s: %q", gaID, banned, scriptSrc)
			}
		}
		if !strings.Contains(scriptSrc, "'self'") {
			t.Errorf("gaID %q: script-src lost 'self': %q", gaID, scriptSrc)
		}
	}
}

// TestCacheControlCarriesNoTransform pins the CDN contract: every response
// the service produces must forbid edge body rewriting, because Cloudflare
// stops injecting its JavaScript Detections inline script (which the CSP
// forbids) when the origin sends no-transform.
func TestCacheControlCarriesNoTransform(t *testing.T) {
	policies := []string{
		CacheControlNoCache,
		CacheControlNoStore,
		CacheControlImmutable,
	}
	for _, policy := range policies {
		if !strings.Contains(policy, "no-transform") {
			t.Errorf("cache-control policy %q lacks no-transform", policy)
		}
		if !strings.Contains(policy, "no-cache") && !strings.Contains(policy, "no-store") && !strings.Contains(policy, "immutable") {
			t.Errorf("cache-control policy %q lacks its caching directive", policy)
		}
	}
}

func TestResolveClientIP(t *testing.T) {
	handler := ResolveClientIP(loopbackProxies(), "X-Forwarded-For")(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(ClientIP(r.Context())))
		}),
	)

	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{
			name:       "trusted proxy reads first forwarded value",
			remoteAddr: "127.0.0.1:40124",
			xff:        "203.0.113.7, 70.41.3.18",
			want:       "203.0.113.7",
		},
		{
			name:       "untrusted peer keeps its own address",
			remoteAddr: "192.0.2.9:51111",
			xff:        "203.0.113.7",
			want:       "192.0.2.9",
		},
		{
			name:       "trusted proxy without header",
			remoteAddr: "127.0.0.1:40124",
			xff:        "",
			want:       "127.0.0.1",
		},
		{
			name:       "malformed forwarded value falls back",
			remoteAddr: "127.0.0.1:40124",
			xff:        "not-an-ip",
			want:       "127.0.0.1",
		},
		{
			name:       "forwarded value with port",
			remoteAddr: "127.0.0.1:40124",
			xff:        "203.0.113.7:1234",
			want:       "203.0.113.7",
		},
		{
			name:       "ipv6 loopback proxy and ipv6 client",
			remoteAddr: "[::1]:40124",
			xff:        "2001:db8::5",
			want:       "2001:db8::5",
		},
		{
			name:       "untrusted ipv6 peer ignores spoofed header",
			remoteAddr: "[2001:db8::9]:51111",
			xff:        "203.0.113.7",
			want:       "2001:db8::9",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				req.Header.Set("X-Forwarded-For", tc.xff)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if got := rec.Body.String(); got != tc.want {
				t.Errorf("ClientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHashIP(t *testing.T) {
	key := bytes.Repeat([]byte{0xaa}, 32)
	first := HashIP(key, "203.0.113.7")
	if len(first) != 16 {
		t.Errorf("hash length = %d, want 16 hex characters", len(first))
	}
	if HashIP(key, "203.0.113.7") != first {
		t.Error("hash is not deterministic for the same key and IP")
	}
	if HashIP(key, "198.51.100.4") == first {
		t.Error("different IPs hash to the same value")
	}
	otherKey := bytes.Repeat([]byte{0xbb}, 32)
	if HashIP(otherKey, "203.0.113.7") == first {
		t.Error("different keys hash to the same value")
	}
	for _, c := range first {
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			t.Errorf("hash contains non-hex character %q", c)
		}
	}
}

func TestRequestLoggerFields(t *testing.T) {
	key := bytes.Repeat([]byte{0x01}, 32)
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	handler := ResolveClientIP(loopbackProxies(), "X-Forwarded-For")(
		RequestLogger(log, func(ip string) string { return HashIP(key, ip) })(
			http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("hello"))
			}),
		),
	)

	req := httptest.NewRequest(http.MethodGet, "/some/path", nil)
	req.RemoteAddr = "127.0.0.1:40124"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("log line is not JSON: %v (%q)", err, buf.String())
	}
	if entry["msg"] != "request" {
		t.Errorf("msg = %v, want request", entry["msg"])
	}
	if entry["method"] != http.MethodGet {
		t.Errorf("method = %v", entry["method"])
	}
	if entry["path"] != "/some/path" {
		t.Errorf("path = %v", entry["path"])
	}
	if entry["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v", entry["status"])
	}
	if entry["bytes"] != float64(5) {
		t.Errorf("bytes = %v, want 5", entry["bytes"])
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Error("duration_ms missing from log line")
	}
	wantHash := HashIP(key, "203.0.113.7")[:8]
	if entry["ip_hash"] != wantHash {
		t.Errorf("ip_hash = %v, want %q", entry["ip_hash"], wantHash)
	}
	if len(entry["ip_hash"].(string)) != 8 {
		t.Errorf("ip_hash length = %d, want 8", len(entry["ip_hash"].(string)))
	}
}

func TestRecoverWrites500(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	handler := SecurityHeaders("", false)(Recover(log)(panicHandler()))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["error"] != "internal_error" {
		t.Errorf("error = %q, want internal_error", body["error"])
	}
	if rec.Header().Get("X-Content-Type-Options") == "" {
		t.Error("500 response is missing security headers")
	}
	if !strings.Contains(buf.String(), "panic recovered") {
		t.Errorf("panic not logged: %q", buf.String())
	}
}

func panicHandler() http.Handler {
	return http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("boom")
	})
}

func TestNewServerTimeouts(t *testing.T) {
	srv := NewServer("127.0.0.1:8080", http.NotFoundHandler())
	checks := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"ReadHeaderTimeout", srv.ReadHeaderTimeout, 5 * time.Second},
		{"ReadTimeout", srv.ReadTimeout, 30 * time.Second},
		{"WriteTimeout", srv.WriteTimeout, 60 * time.Second},
		{"IdleTimeout", srv.IdleTimeout, 120 * time.Second},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if srv.MaxHeaderBytes != 1<<20 {
		t.Errorf("MaxHeaderBytes = %d, want 1 MiB", srv.MaxHeaderBytes)
	}
}

func TestClientIPWithoutMiddleware(t *testing.T) {
	if got := ClientIP(context.Background()); got != "" {
		t.Errorf("ClientIP = %q, want empty string outside the middleware", got)
	}
}
