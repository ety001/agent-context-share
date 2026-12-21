package api

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ety001/agent-context-share/internal/store"
)

// captureStore records the CreateShare input and returns canned results.
type captureStore struct {
	stubStore
	got   store.CreateShareInput
	share store.Share
	err   error
}

func (c *captureStore) CreateShare(_ context.Context, in store.CreateShareInput) (store.Share, error) {
	c.got = in
	return c.share, c.err
}

// getStore serves canned GetShare results and records the looked-up id.
type getStore struct {
	stubStore
	gotID string
	share store.Share
	err   error
}

func (g *getStore) GetShare(_ context.Context, id string) (store.Share, error) {
	g.gotID = id
	return g.share, g.err
}

// postShare performs a POST /api/shares with the given content type, body,
// peer address and forwarded header (empty values keep the defaults).
func postShare(t *testing.T, h http.Handler, contentType, body, remoteAddr, xff string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	}
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestCreateShareRawMarkdown covers the raw text/markdown body form.
func TestCreateShareRawMarkdown(t *testing.T) {
	st := &captureStore{
		share: store.Share{ID: "k3X9mQ2a", Title: "derived"},
	}
	cfg := testConfig()
	h := New(cfg, st, discardLogger())

	body := "# My note\n\nsome text"
	rec := postShare(t, h, "text/markdown", body, "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}

	resp := decodeBody(t, rec)
	if resp["id"] != "k3X9mQ2a" {
		t.Errorf("id = %v, want k3X9mQ2a", resp["id"])
	}
	if resp["url"] != cfg.BaseURL+"/share/k3X9mQ2a" {
		t.Errorf("url = %v, want %s", resp["url"], cfg.BaseURL+"/share/k3X9mQ2a")
	}
	if resp["title"] != "derived" {
		t.Errorf("title = %v, want derived", resp["title"])
	}

	if st.got.Content != body {
		t.Errorf("stored content = %q, want %q", st.got.Content, body)
	}
	if st.got.Title != "My note" {
		t.Errorf("derived title = %q, want My note", st.got.Title)
	}
	if st.got.TTL != cfg.ShareTTL {
		t.Errorf("ttl = %s, want %s", st.got.TTL, cfg.ShareTTL)
	}
	if st.got.IPHourlyMax != cfg.IPHourlyMax || st.got.DailyMax != cfg.DailyMax {
		t.Errorf("limits = %d/%d, want %d/%d", st.got.IPHourlyMax, st.got.DailyMax, cfg.IPHourlyMax, cfg.DailyMax)
	}
	if st.got.IPHash == "" {
		t.Error("ip hash is empty")
	}
}

// TestCreateShareJSON covers the JSON body form and client titles.
func TestCreateShareJSON(t *testing.T) {
	st := &captureStore{share: store.Share{ID: "abcd2345"}}
	h := New(testConfig(), st, discardLogger())

	rec := postShare(t, h, "application/json", `{"content":"hello world","title":"  Custom  "}`, "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	if st.got.Title != "Custom" {
		t.Errorf("title = %q, want Custom", st.got.Title)
	}
	if st.got.Content != "hello world" {
		t.Errorf("content = %q, want hello world", st.got.Content)
	}

	rec = postShare(t, h, "application/json; charset=utf-8", `{"content":"# H\nbody"}`, "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("charset json status = %d, want 201", rec.Code)
	}
	if st.got.Title != "H" {
		t.Errorf("derived title = %q, want H", st.got.Title)
	}
}

// TestCreateShareUnsupportedMediaType covers 415 for every other media type.
func TestCreateShareUnsupportedMediaType(t *testing.T) {
	h := New(testConfig(), nil, discardLogger())
	for _, ct := range []string{"application/xml", "text/html", "application/x-www-form-urlencoded", ""} {
		rec := postShare(t, h, ct, "<x/>", "", "")
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: status = %d, want 415", ct, rec.Code)
		}
		if body := decodeBody(t, rec); body["error"] != "unsupported_media_type" {
			t.Errorf("Content-Type %q: error = %v, want unsupported_media_type", ct, body["error"])
		}
	}
}

// TestCreateShareValidation covers 400 and 413 request validation.
func TestCreateShareValidation(t *testing.T) {
	cfg := testConfig()
	cfg.MaxContentBytes = 100
	h := New(cfg, &captureStore{}, discardLogger())

	cases := []struct {
		name        string
		contentType string
		body        string
		status      int
		code        string
	}{
		{"malformed json", "application/json", `{"content":`, http.StatusBadRequest, "invalid_request"},
		{"json without content", "application/json", `{"title":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"json empty content", "application/json", `{"content":"  "}`, http.StatusBadRequest, "invalid_request"},
		{"json title too long", "application/json", `{"content":"x","title":"` + strings.Repeat("t", 201) + `"}`, http.StatusBadRequest, "invalid_request"},
		{"empty raw body", "text/markdown", "  ", http.StatusBadRequest, "invalid_request"},
		{"oversize content", "text/plain", strings.Repeat("a", 101), http.StatusRequestEntityTooLarge, "content_too_large"},
		{"body over hard limit", "text/markdown", `{"content":"` + strings.Repeat("a", 17000) + `"}`, http.StatusRequestEntityTooLarge, "content_too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postShare(t, h, tc.contentType, tc.body, "", "")
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body.String())
			}
			if body := decodeBody(t, rec); body["error"] != tc.code {
				t.Errorf("error = %v, want %s", body["error"], tc.code)
			}
		})
	}
}

// TestCreateShareInvalidUTF8 covers 400 for non-UTF-8 bodies.
func TestCreateShareInvalidUTF8(t *testing.T) {
	h := New(testConfig(), &captureStore{}, discardLogger())

	req := httptest.NewRequest(http.MethodPost, "/api/shares", bytes.NewReader([]byte{0xff, 0xfe, 0x01}))
	req.Header.Set("Content-Type", "text/markdown")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "invalid_request" {
		t.Errorf("error = %v, want invalid_request", body["error"])
	}
}

// TestReadShare covers the 200/404/410 responses of GET /api/shares/{id}.
func TestReadShare(t *testing.T) {
	share := store.Share{
		ID:        "k3X9mQ2a",
		Title:     "note",
		Content:   "body",
		CreatedAt: time.Unix(1766371200, 0).UTC(),
		ExpiresAt: time.Unix(1766371200, 0).UTC().Add(time.Hour),
	}
	cfg := testConfig()

	gs := &getStore{share: share}
	h := New(cfg, gs, discardLogger())
	rec := do(t, h, http.MethodGet, "/api/shares/k3X9mQ2a")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := decodeBody(t, rec)
	if body["content"] != "body" || body["title"] != "note" || body["url"] != cfg.BaseURL+"/share/k3X9mQ2a" {
		t.Errorf("body = %v", body)
	}
	if gs.gotID != "k3X9mQ2a" {
		t.Errorf("looked up id = %q", gs.gotID)
	}

	gs = &getStore{err: store.ErrNotFound}
	h = New(cfg, gs, discardLogger())
	rec = do(t, h, http.MethodGet, "/api/shares/k3X9mQ2a")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not found status = %d, want 404", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "not_found" {
		t.Errorf("error = %v, want not_found", body["error"])
	}

	gs = &getStore{err: store.ErrExpired}
	h = New(cfg, gs, discardLogger())
	rec = do(t, h, http.MethodGet, "/api/shares/k3X9mQ2a")
	if rec.Code != http.StatusGone {
		t.Fatalf("expired status = %d, want 410", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "expired" {
		t.Errorf("error = %v, want expired", body["error"])
	}

	// Malformed ids answer 404 without touching the store.
	gs = &getStore{share: share}
	h = New(cfg, gs, discardLogger())
	for _, id := range []string{"short", "toolongid123", "with-dash!", "%20space%20"} {
		rec = do(t, h, http.MethodGet, "/api/shares/"+id)
		if rec.Code != http.StatusNotFound {
			t.Errorf("id %q: status = %d, want 404", id, rec.Code)
		}
	}
	if gs.gotID != "" {
		t.Errorf("store consulted for a malformed id %q", gs.gotID)
	}
}

// TestRateLimitResponse covers the 429 body, Retry-After header and the
// minimum hint for sub-second waits.
func TestRateLimitResponse(t *testing.T) {
	cfg := testConfig()

	st := &captureStore{err: &store.RateLimitError{Scope: store.RateLimitIPHourly, RetryAfter: 90 * time.Second}}
	h := New(cfg, st, discardLogger())
	rec := postShare(t, h, "text/markdown", "body", "", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "90" {
		t.Errorf("Retry-After = %q, want 90", got)
	}
	body := decodeBody(t, rec)
	if body["error"] != "rate_limited" || body["scope"] != "ip_hourly" {
		t.Errorf("body = %v", body)
	}
	if n, ok := body["retry_after"].(float64); !ok || n != 90 {
		t.Errorf("retry_after = %v, want 90", body["retry_after"])
	}

	st = &captureStore{err: &store.RateLimitError{Scope: store.RateLimitDailyGlobal, RetryAfter: 1500 * time.Second}}
	h = New(cfg, st, discardLogger())
	rec = postShare(t, h, "text/markdown", "body", "", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
	body = decodeBody(t, rec)
	if body["scope"] != "daily_global" {
		t.Errorf("scope = %v, want daily_global", body["scope"])
	}

	st = &captureStore{err: &store.RateLimitError{Scope: store.RateLimitIPHourly, RetryAfter: 400 * time.Millisecond}}
	h = New(cfg, st, discardLogger())
	rec = postShare(t, h, "text/markdown", "body", "", "")
	if got := rec.Header().Get("Retry-After"); got != "1" {
		t.Errorf("Retry-After = %q, want 1 (minimum)", got)
	}
}

// TestLogsCarryNoPlainIP proves request logs carry the hashed client IP only,
// never the peer address or forwarded header values.
func TestLogsCarryNoPlainIP(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(buf, nil))

	st := &captureStore{share: store.Share{ID: "abcd2345"}}
	h := New(testConfig(), st, logger)

	req := httptest.NewRequest(http.MethodPost, "/api/shares", strings.NewReader("body"))
	req.Header.Set("Content-Type", "text/markdown")
	req.RemoteAddr = "203.0.113.9:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.5")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}

	logs := buf.String()
	if !strings.Contains(logs, "ip_hash") {
		t.Errorf("request log is missing ip_hash: %s", logs)
	}
	for _, secret := range []string{"203.0.113.9", "198.51.100.5"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain the plain IP %s: %s", secret, logs)
		}
	}
}
