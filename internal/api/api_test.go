package api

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

	"github.com/ety001/agent-context-share/internal/config"
	"github.com/ety001/agent-context-share/internal/store"
)

// stubStore is a ShareStore with a canned result for every method.
type stubStore struct{ err error }

func (s stubStore) Ping(_ context.Context) error { return s.err }

func (s stubStore) CreateShare(context.Context, store.CreateShareInput) (store.Share, error) {
	return store.Share{}, s.err
}

func (s stubStore) GetShare(context.Context, string) (store.Share, error) {
	return store.Share{}, s.err
}

// testConfig returns a minimal valid configuration for handler tests.
func testConfig() *config.Config {
	_, loopback, _ := net.ParseCIDR("127.0.0.0/8")
	return &config.Config{
		ListenAddr:      "127.0.0.1:0",
		DatabaseURL:     "postgres://acs@127.0.0.1:5433/acs?sslmode=disable",
		BaseURL:         "http://localhost:8080",
		DailyMax:        config.DefaultDailyMax,
		IPHourlyMax:     config.DefaultIPHourlyMax,
		ShareTTL:        config.DefaultShareTTL,
		MaxContentBytes: config.DefaultMaxContentBytes,
		CleanupInterval: config.DefaultCleanupInterval,
		TrustedProxies:  []*net.IPNet{loopback},
		ClientIPHeader:  "X-Forwarded-For",
		IPHashKey:       bytes.Repeat([]byte{0x02}, 32),
		GAID:            "",
		GitHubURL:       "https://github.com/ety001/agent-context-share",
		LogLevel:        "info",
	}
}

// discardLogger returns a logger that throws everything away.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

// do performs a request against the full handler chain.
func do(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v (%q)", err, rec.Body.String())
	}
	return body
}

func TestHealthz(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	rec := do(t, h, http.MethodGet, "/healthz")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Errorf("body = %q", rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store, no-transform" {
		t.Errorf("Cache-Control = %q, want no-store, no-transform", got)
	}
	// The middleware stack must apply the full security header set.
	for _, name := range []string{
		"Content-Security-Policy",
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Referrer-Policy",
		"Permissions-Policy",
		"Cross-Origin-Resource-Policy",
	} {
		if rec.Header().Get(name) == "" {
			t.Errorf("header %s is missing", name)
		}
	}
}

func TestReadyz(t *testing.T) {
	cases := []struct {
		name   string
		db     ShareStore
		status int
		err    string
	}{
		{"healthy database", stubStore{err: nil}, http.StatusOK, ""},
		{"database down", stubStore{err: context.DeadlineExceeded}, http.StatusServiceUnavailable, "unavailable"},
		{"database not configured", nil, http.StatusServiceUnavailable, "unavailable"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := New(testConfig(), tc.db, discardLogger())
			rec := do(t, h, http.MethodGet, "/readyz")
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			body := decodeBody(t, rec)
			if tc.err != "" && body["error"] != tc.err {
				t.Errorf("error = %v, want %q", body["error"], tc.err)
			}
		})
	}
}

// TestShareEndpointsWithoutDatabase checks the error paths that are reachable
// without a store: content-type negotiation and the 503 fallback.
func TestShareEndpointsWithoutDatabase(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())

	// A missing Content-Type never reaches the store.
	rec := do(t, h, http.MethodPost, "/api/shares")
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("POST /api/shares without Content-Type status = %d, want 415", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "unsupported_media_type" {
		t.Errorf("POST /api/shares error = %v, want unsupported_media_type", body["error"])
	}

	// A valid body without a store answers 503.
	req := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader("# hi\nbody"))
	req.Header.Set("Content-Type", "text/markdown")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/shares without database status = %d, want 503", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "unavailable" {
		t.Errorf("POST /api/shares without database error = %v, want unavailable", body["error"])
	}

	rec = do(t, h, http.MethodGet, "/api/shares/k3X9mQ2a")
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /api/shares/{id} without database status = %d, want 503", rec.Code)
	}

	rec = do(t, h, http.MethodGet, "/api/shares")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /api/shares status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodPost {
		t.Errorf("Allow = %q, want POST", got)
	}

	rec = do(t, h, http.MethodDelete, "/api/shares/k3X9mQ2a")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE /api/shares/{id} status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodGet {
		t.Errorf("Allow = %q, want GET", got)
	}
}

func TestMethodNotAllowedOnHealthRoutes(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	for _, path := range []string{"/healthz", "/readyz"} {
		rec := do(t, h, http.MethodPost, path)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s status = %d, want 405", path, rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != http.MethodGet {
			t.Errorf("POST %s Allow = %q, want GET", path, got)
		}
	}
}

func TestUnknownAPIPath(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	rec := do(t, h, http.MethodGet, "/api/nope")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "not_found" {
		t.Errorf("error = %v, want not_found", body["error"])
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store, no-transform" {
		t.Errorf("Cache-Control = %q, want no-store, no-transform", got)
	}
}

func TestCSPFollowsGAID(t *testing.T) {
	cfg := testConfig()
	h := New(cfg, nil, discardLogger())
	rec := do(t, h, http.MethodGet, "/healthz")
	csp := rec.Header().Get("Content-Security-Policy")
	if strings.Contains(csp, "googletagmanager") || strings.Contains(csp, "google-analytics") {
		t.Errorf("CSP contains GA domains with empty ACS_GA_ID: %q", csp)
	}

	cfg.GAID = "G-TESTID"
	h = New(cfg, nil, discardLogger())
	rec = do(t, h, http.MethodGet, "/healthz")
	csp = rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"googletagmanager.com", "google-analytics.com"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP does not contain %s with GA enabled: %q", want, csp)
		}
	}
}

func TestHSTSFollowsBaseURL(t *testing.T) {
	cfg := testConfig()
	h := New(cfg, nil, discardLogger())
	if got := do(t, h, http.MethodGet, "/healthz").Header().Get("Strict-Transport-Security"); got != "" {
		t.Errorf("HSTS = %q for http base URL, want none", got)
	}

	cfg.BaseURL = "https://example.com"
	cfg.HSTS = true
	h = New(cfg, nil, discardLogger())
	if got := do(t, h, http.MethodGet, "/healthz").Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Errorf("HSTS = %q, want includeSubDomains policy", got)
	}
}
