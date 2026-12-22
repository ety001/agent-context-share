package api

// Integration tests for the share endpoints against a real PostgreSQL. They
// run only when ACS_TEST_DATABASE_URL is set (CI provides a service
// container; locally use the compose database). Every test gets its own
// schema so tests can share one database without interfering.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ety001/agent-context-share/internal/config"
	"github.com/ety001/agent-context-share/internal/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// integrationEnv connects to the integration database, builds a migrated
// store on an isolated schema and returns the handler, config, store and a
// raw pool pinned to the same schema for assertions.
func integrationEnv(t *testing.T, mutate func(*config.Config)) (http.Handler, *config.Config, *store.Store, *pgxpool.Pool) {
	t.Helper()
	databaseURL := os.Getenv("ACS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACS_TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	admin, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect admin pool: %v", err)
	}
	schema := "acs_test_" + randomSuffix(t)
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatalf("create schema %s: %v", schema, err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	})

	poolURL := withSearchPath(t, databaseURL, schema)
	st, err := store.New(ctx, poolURL)
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertPool, err := pgxpool.New(ctx, poolURL)
	if err != nil {
		t.Fatalf("connect assertion pool: %v", err)
	}
	t.Cleanup(assertPool.Close)

	cfg := testConfig()
	if mutate != nil {
		mutate(cfg)
	}
	return New(cfg, st, discardLogger()), cfg, st, assertPool
}

// withSearchPath appends a search_path runtime parameter to a database URL.
func withSearchPath(t *testing.T, databaseURL, schema string) string {
	t.Helper()
	u, err := url.Parse(databaseURL)
	if err != nil {
		t.Fatalf("parse ACS_TEST_DATABASE_URL: %v", err)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	return u.String()
}

// randomSuffix returns a short random lowercase identifier for schema names.
func randomSuffix(t *testing.T) string {
	t.Helper()
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		t.Fatalf("generate random suffix: %v", err)
	}
	return hex.EncodeToString(buf[:])
}

// idFromBody extracts the share id from a 201 body.
func idFromBody(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	return body.ID
}

// TestSharesCreateAndReadFlow covers both POST forms and the read-back path.
func TestSharesCreateAndReadFlow(t *testing.T) {
	h, cfg, _, _ := integrationEnv(t, nil)

	// JSON form.
	rec := postShare(t, h, "application/json", `{"content":"# JSON Note\n\nbody","title":"Custom Title"}`, "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("json status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var created struct {
		ID        string    `json:"id"`
		URL       string    `json:"url"`
		Title     string    `json:"title"`
		CreatedAt time.Time `json:"created_at"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode 201 body: %v", err)
	}
	if !isValidShareID(created.ID) {
		t.Errorf("id %q is not an 8-character base62 identifier", created.ID)
	}
	if created.URL != cfg.BaseURL+"/share/"+created.ID {
		t.Errorf("url = %q, want %q", created.URL, cfg.BaseURL+"/share/"+created.ID)
	}
	if created.Title != "Custom Title" {
		t.Errorf("title = %q, want Custom Title", created.Title)
	}
	if created.ExpiresAt.Sub(created.CreatedAt) != cfg.ShareTTL {
		t.Errorf("expires_at - created_at = %s, want %s", created.ExpiresAt.Sub(created.CreatedAt), cfg.ShareTTL)
	}

	rec = do(t, h, http.MethodGet, "/api/shares/"+created.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode get body: %v", err)
	}
	if got["title"] != "Custom Title" || got["content"] != "# JSON Note\n\nbody" {
		t.Errorf("get body = %v", got)
	}
	if cache := rec.Header().Get("Cache-Control"); cache != "no-store, no-transform" {
		t.Errorf("Cache-Control = %q, want no-store, no-transform", cache)
	}

	// Raw markdown form: the whole body is the content, title derived.
	rec = postShare(t, h, "text/markdown", "# Raw Note\n\nraw body", "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("raw status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	rawCreated := idFromBody(t, rec)
	rec = do(t, h, http.MethodGet, "/api/shares/"+rawCreated)
	if rec.Code != http.StatusOK {
		t.Fatalf("raw get status = %d, want 200", rec.Code)
	}
	var rawGot map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rawGot); err != nil {
		t.Fatalf("decode raw get body: %v", err)
	}
	if rawGot["title"] != "Raw Note" {
		t.Errorf("raw title = %v, want Raw Note", rawGot["title"])
	}
}

// TestSharesExpiryAndSweep covers 410 after expiry and 404 after sweeping.
func TestSharesExpiryAndSweep(t *testing.T) {
	h, _, st, _ := integrationEnv(t, func(c *config.Config) { c.ShareTTL = 2 * time.Second })

	rec := postShare(t, h, "text/markdown", "# Ephemeral\n\nbody", "", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	shareID := idFromBody(t, rec)

	if rec = do(t, h, http.MethodGet, "/api/shares/"+shareID); rec.Code != http.StatusOK {
		t.Fatalf("fresh get status = %d, want 200", rec.Code)
	}

	time.Sleep(2100 * time.Millisecond)

	if rec = do(t, h, http.MethodGet, "/api/shares/"+shareID); rec.Code != http.StatusGone {
		t.Fatalf("expired get status = %d, want 410 (%s)", rec.Code, rec.Body.String())
	}
	if body := decodeBody(t, rec); body["error"] != "expired" {
		t.Errorf("error = %v, want expired", body["error"])
	}

	if _, err := st.Sweep(context.Background()); err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if rec = do(t, h, http.MethodGet, "/api/shares/"+shareID); rec.Code != http.StatusNotFound {
		t.Fatalf("swept get status = %d, want 404", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "not_found" {
		t.Errorf("error = %v, want not_found", body["error"])
	}
}

// TestSharesIPHourlyLimit covers the per-IP cap, the Retry-After hint and
// that rejected requests do not consume quota.
func TestSharesIPHourlyLimit(t *testing.T) {
	h, _, st, pool := integrationEnv(t, func(c *config.Config) {
		c.IPHourlyMax = 2
		c.DailyMax = 100000
	})

	for i := 0; i < 2; i++ {
		if rec := postShare(t, h, "text/markdown", "body", "", ""); rec.Code != http.StatusCreated {
			t.Fatalf("create %d status = %d, want 201 (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	rec := postShare(t, h, "text/markdown", "body", "", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("third create status = %d, want 429 (%s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["error"] != "rate_limited" || body["scope"] != "ip_hourly" {
		t.Errorf("body = %v", body)
	}
	retryAfter, ok := body["retry_after"].(float64)
	if !ok || retryAfter <= 0 || retryAfter > 3600 {
		t.Errorf("retry_after = %v, want within (0, 3600]", body["retry_after"])
	}
	header := rec.Header().Get("Retry-After")
	if n, err := strconv.Atoi(header); err != nil || n <= 0 {
		t.Errorf("Retry-After header = %q, want a positive integer", header)
	}

	// The rejected request must not have consumed quota: raising the cap
	// makes the very next request succeed.
	var count int
	if err := pool.QueryRow(context.Background(), "SELECT count FROM rate_ip_hourly").Scan(&count); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	if count != 2 {
		t.Errorf("counter = %d, want 2 (a rejected request must not consume quota)", count)
	}

	raised := testConfig()
	raised.IPHourlyMax = 10
	rec = postShare(t, New(raised, st, discardLogger()), "text/markdown", "body", "", "")
	if rec.Code != http.StatusCreated {
		t.Errorf("raised-cap create status = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
}

// TestSharesDailyLimit covers the global daily cap.
func TestSharesDailyLimit(t *testing.T) {
	h, _, _, _ := integrationEnv(t, func(c *config.Config) {
		c.DailyMax = 3
		c.IPHourlyMax = 100
	})

	for i := 0; i < 3; i++ {
		rec := postShare(t, h, "text/markdown", "body", fmt.Sprintf("198.51.100.%d:9999", i+1), "")
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %d status = %d, want 201 (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	rec := postShare(t, h, "text/markdown", "body", "198.51.100.9:9999", "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("fourth create status = %d, want 429 (%s)", rec.Code, rec.Body.String())
	}
	body := decodeBody(t, rec)
	if body["scope"] != "daily_global" {
		t.Errorf("scope = %v, want daily_global", body["scope"])
	}
	if n, ok := body["retry_after"].(float64); !ok || n <= 0 || n > 86400 {
		t.Errorf("retry_after = %v, want within (0, 86400]", body["retry_after"])
	}
}

// TestSharesConcurrentCreate is the atomic-counter proof over HTTP: exactly
// DailyMax creations succeed out of many racing requests, without any 5xx.
func TestSharesConcurrentCreate(t *testing.T) {
	h, _, _, pool := integrationEnv(t, func(c *config.Config) {
		c.DailyMax = 10
		c.IPHourlyMax = 100
	})

	const (
		total    = 50
		dailyMax = 10
	)

	var (
		mu      sync.Mutex
		created int
		limited int
		other   []string
	)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			remote := fmt.Sprintf("10.1.%d.%d:%d", n/250, n%250, 40000+n)
			rec := postShare(t, h, "text/markdown", "body", remote, "")
			mu.Lock()
			defer mu.Unlock()
			switch rec.Code {
			case http.StatusCreated:
				created++
			case http.StatusTooManyRequests:
				limited++
			default:
				other = append(other, fmt.Sprintf("goroutine %d: status %d body %s", n, rec.Code, rec.Body.String()))
			}
		}(i)
	}
	wg.Wait()

	if len(other) > 0 {
		t.Fatalf("unexpected responses: %v", other)
	}
	if created != dailyMax {
		t.Errorf("created = %d, want exactly %d", created, dailyMax)
	}
	if limited != total-dailyMax {
		t.Errorf("limited = %d, want %d", limited, total-dailyMax)
	}

	var rows int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM shares").Scan(&rows); err != nil {
		t.Fatalf("count shares: %v", err)
	}
	if rows != dailyMax {
		t.Errorf("shares rows = %d, want %d", rows, dailyMax)
	}
}

// TestSharesForwardedHeaderSpoof proves that a spoofed forwarded header from
// an untrusted peer cannot bypass the per-IP limit, while a trusted proxy's
// forwarded value is honored.
func TestSharesForwardedHeaderSpoof(t *testing.T) {
	h, _, _, _ := integrationEnv(t, func(c *config.Config) {
		c.IPHourlyMax = 2
		c.DailyMax = 100000
	})

	// Same untrusted peer, rotating X-Forwarded-For values.
	for i := 0; i < 2; i++ {
		rec := postShare(t, h, "text/markdown", "body", "203.0.113.9:5555", fmt.Sprintf("198.51.100.%d", i+1))
		if rec.Code != http.StatusCreated {
			t.Fatalf("spoofed create %d status = %d, want 201", i+1, rec.Code)
		}
	}
	rec := postShare(t, h, "text/markdown", "body", "203.0.113.9:5555", "198.51.100.3")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("spoofed third create status = %d, want 429 (a spoofed header must not bypass the limit)", rec.Code)
	}
	if body := decodeBody(t, rec); body["scope"] != "ip_hourly" {
		t.Errorf("scope = %v, want ip_hourly", body["scope"])
	}

	// A trusted loopback proxy's forwarded value defines the client IP.
	for i := 0; i < 2; i++ {
		rec := postShare(t, h, "text/markdown", "body", "127.0.0.1:6000", "198.51.100.77")
		if rec.Code != http.StatusCreated {
			t.Fatalf("trusted create %d status = %d, want 201", i+1, rec.Code)
		}
	}
	rec = postShare(t, h, "text/markdown", "body", "127.0.0.1:6000", "198.51.100.78")
	if rec.Code != http.StatusCreated {
		t.Fatalf("trusted new-xff create status = %d, want 201 (a new client IP has its own bucket)", rec.Code)
	}
}

// TestSharesBadRequests covers the remaining contract errors end to end.
func TestSharesBadRequests(t *testing.T) {
	h, _, _, _ := integrationEnv(t, func(c *config.Config) { c.MaxContentBytes = 100 })

	cases := []struct {
		name        string
		contentType string
		body        string
		status      int
		code        string
	}{
		{"xml", "application/xml", "<x/>", http.StatusUnsupportedMediaType, "unsupported_media_type"},
		{"empty raw", "text/markdown", " ", http.StatusBadRequest, "invalid_request"},
		{"json missing content", "application/json", `{"title":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"malformed json", "application/json", `{"content":`, http.StatusBadRequest, "invalid_request"},
		{"oversize content", "text/plain", strings.Repeat("a", 101), http.StatusRequestEntityTooLarge, "content_too_large"},
		{"oversize body", "text/markdown", `{"content":"` + strings.Repeat("a", 17000) + `"}`, http.StatusRequestEntityTooLarge, "content_too_large"},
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

	// Non-UTF-8 body.
	req := httptest.NewRequest(http.MethodPost, "/api/shares", bytes.NewReader([]byte{0xff, 0xfe, 0x01}))
	req.Header.Set("Content-Type", "text/markdown")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("invalid utf-8 status = %d, want 400", rec.Code)
	}
	if body := decodeBody(t, rec); body["error"] != "invalid_request" {
		t.Errorf("error = %v, want invalid_request", body["error"])
	}
}
