package store

// Integration tests for the data layer against a real PostgreSQL. They run
// only when ACS_TEST_DATABASE_URL is set (CI provides a service container;
// locally use the compose database). Every test gets its own schema so tests
// can share one database without interfering.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// testStore connects to the integration database and returns a migrated
// store on a fresh, isolated schema. It skips when ACS_TEST_DATABASE_URL is
// unset.
func testStore(t *testing.T) *Store {
	t.Helper()
	databaseURL := os.Getenv("ACS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACS_TEST_DATABASE_URL not set; skipping integration test")
	}
	return newSchemaStore(t, databaseURL)
}

// newSchemaStore creates a fresh schema in the integration database, applies
// all migrations into it (search_path pinned to the schema) and returns a
// store on top. The schema is dropped when the test finishes.
func newSchemaStore(t *testing.T, databaseURL string) *Store {
	t.Helper()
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

	st, err := New(ctx, withSearchPath(t, databaseURL, schema))
	if err != nil {
		t.Fatalf("connect store: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var current string
	if err := st.pool.QueryRow(ctx, "SELECT current_schema()").Scan(&current); err != nil {
		t.Fatalf("read current schema: %v", err)
	}
	if current != schema {
		t.Fatalf("search_path is not isolated: current_schema() = %q, want %q", current, schema)
	}
	return st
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

// TestMigrateIsIdempotent runs the migration twice and checks the schema is
// created exactly once and the version recorded.
func TestMigrateIsIdempotent(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("second migration run failed: %v", err)
	}

	for _, table := range []string{"shares", "rate_ip_hourly", "rate_daily", "schema_migrations"} {
		var count int
		if err := st.pool.QueryRow(ctx,
			"SELECT count(*) FROM information_schema.tables WHERE table_schema = current_schema() AND table_name = $1",
			table,
		).Scan(&count); err != nil {
			t.Fatalf("check table %s: %v", table, err)
		}
		if count != 1 {
			t.Errorf("table %s exists %d times, want 1", table, count)
		}
	}

	var version int
	if err := st.pool.QueryRow(ctx, "SELECT version FROM schema_migrations").Scan(&version); err != nil {
		t.Fatalf("read schema_migrations: %v", err)
	}
	if version != 1 {
		t.Errorf("recorded version = %d, want 1", version)
	}
}

// TestCreateShareRateLimits covers the per-IP hourly counter, the untouched
// quota after rejection and recovery once the cap is raised.
func TestCreateShareRateLimits(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	input := func(ipHash string, hourlyMax int) CreateShareInput {
		return CreateShareInput{
			Content:     "# note\n\nbody",
			Title:       "note",
			IPHash:      ipHash,
			TTL:         time.Hour,
			IPHourlyMax: hourlyMax,
			DailyMax:    100000,
		}
	}

	for i := 0; i < 2; i++ {
		if _, err := st.CreateShare(ctx, input("ip-a", 2)); err != nil {
			t.Fatalf("create %d: %v", i+1, err)
		}
	}
	_, err := st.CreateShare(ctx, input("ip-a", 2))
	var rlErr *RateLimitError
	if !errors.As(err, &rlErr) {
		t.Fatalf("third create error = %v, want *RateLimitError", err)
	}
	if rlErr.Scope != RateLimitIPHourly {
		t.Errorf("scope = %q, want ip_hourly", rlErr.Scope)
	}
	if rlErr.RetryAfter <= 0 || rlErr.RetryAfter > time.Hour {
		t.Errorf("retry after = %s, want within (0, 1h]", rlErr.RetryAfter)
	}

	// The rejected request must not have consumed quota.
	var count int
	if err := st.pool.QueryRow(ctx, "SELECT count FROM rate_ip_hourly WHERE ip_hash = 'ip-a'").Scan(&count); err != nil {
		t.Fatalf("read counter: %v", err)
	}
	if count != 2 {
		t.Errorf("counter = %d, want 2 (a rejected request must not consume quota)", count)
	}

	// Raising the cap lets the same client through.
	if _, err := st.CreateShare(ctx, input("ip-a", 10)); err != nil {
		t.Errorf("create with raised cap: %v", err)
	}
}

// TestCreateShareDailyLimit covers the global daily counter.
func TestCreateShareDailyLimit(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	input := func(n int) CreateShareInput {
		return CreateShareInput{
			Content:     "body",
			IPHash:      fmt.Sprintf("daily-%d", n),
			TTL:         time.Hour,
			IPHourlyMax: 100,
			DailyMax:    3,
		}
	}
	for i := 0; i < 3; i++ {
		if _, err := st.CreateShare(ctx, input(i)); err != nil {
			t.Fatalf("create %d: %v", i+1, err)
		}
	}
	_, err := st.CreateShare(ctx, input(99))
	var rlErr *RateLimitError
	if !errors.As(err, &rlErr) {
		t.Fatalf("fourth create error = %v, want *RateLimitError", err)
	}
	if rlErr.Scope != RateLimitDailyGlobal {
		t.Errorf("scope = %q, want daily_global", rlErr.Scope)
	}
	if rlErr.RetryAfter <= 0 || rlErr.RetryAfter > 24*time.Hour {
		t.Errorf("retry after = %s, want within (0, 24h]", rlErr.RetryAfter)
	}
}

// TestGetShareStates covers the found, expired and missing states.
func TestGetShareStates(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	created, err := st.CreateShare(ctx, CreateShareInput{
		Content:     "# heading\n\ncontent body",
		Title:       "heading",
		IPHash:      "get-ip",
		TTL:         time.Second,
		IPHourlyMax: 10,
		DailyMax:    100,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := st.GetShare(ctx, created.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Content != created.Content || got.Title != created.Title {
		t.Errorf("share = %+v, want content and title preserved", got)
	}

	time.Sleep(1100 * time.Millisecond)
	if _, err := st.GetShare(ctx, created.ID); !errors.Is(err, ErrExpired) {
		t.Errorf("expired get error = %v, want ErrExpired", err)
	}

	if _, err := st.GetShare(ctx, "missing1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing get error = %v, want ErrNotFound", err)
	}
}

// TestSweepDeletesExpiredAndStale verifies the sweeper removes expired
// shares and stale counters while keeping fresh rows.
func TestSweepDeletesExpiredAndStale(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	created, err := st.CreateShare(ctx, CreateShareInput{
		Content:     "body",
		IPHash:      "sweep-ip",
		TTL:         200 * time.Millisecond,
		IPHourlyMax: 10,
		DailyMax:    100,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Stale counters that must be swept and fresh ones that must survive.
	staleStatements := []string{
		"INSERT INTO rate_ip_hourly (ip_hash, bucket, count) VALUES ('stale', now() - interval '3 hours', 1)",
		"INSERT INTO rate_daily (day, count) VALUES (CURRENT_DATE - 8, 1)",
		"INSERT INTO rate_ip_hourly (ip_hash, bucket, count) VALUES ('fresh', date_trunc('hour', now()), 1)",
	}
	for _, stmt := range staleStatements {
		if _, err := st.pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed counter: %v", err)
		}
	}

	time.Sleep(300 * time.Millisecond)

	res, err := st.Sweep(ctx)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if res.Shares != 1 || res.IPHourly != 1 || res.Daily != 1 {
		t.Errorf("sweep result = %+v, want shares=1 ip_hourly=1 daily=1", res)
	}

	if _, err := st.GetShare(ctx, created.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("swept get error = %v, want ErrNotFound", err)
	}

	var hourly, daily int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM rate_ip_hourly").Scan(&hourly); err != nil {
		t.Fatalf("count hourly rows: %v", err)
	}
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM rate_daily").Scan(&daily); err != nil {
		t.Fatalf("count daily rows: %v", err)
	}
	if hourly != 2 || daily != 1 {
		t.Errorf("after sweep hourly = %d (want 2, fresh buckets only) daily = %d (want 1, today only)", hourly, daily)
	}
}

// TestCreateShareConcurrent is the atomic-counter proof: exactly DailyMax
// creations succeed when many run at once, and the share table matches.
func TestCreateShareConcurrent(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()

	const (
		total    = 50
		dailyMax = 10
	)

	var (
		mu      sync.Mutex
		created int
		limited int
		failed  []string
	)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, err := st.CreateShare(ctx, CreateShareInput{
				Content:     "body",
				IPHash:      fmt.Sprintf("conc-%d", n),
				TTL:         time.Hour,
				IPHourlyMax: 100,
				DailyMax:    dailyMax,
			})
			mu.Lock()
			defer mu.Unlock()
			var rlErr *RateLimitError
			switch {
			case err == nil:
				created++
			case errors.As(err, &rlErr) && rlErr.Scope == RateLimitDailyGlobal:
				limited++
			default:
				failed = append(failed, fmt.Sprintf("goroutine %d: %v", n, err))
			}
		}(i)
	}
	wg.Wait()

	if len(failed) > 0 {
		t.Fatalf("unexpected failures: %v", failed)
	}
	if created != dailyMax {
		t.Errorf("created = %d, want exactly %d", created, dailyMax)
	}
	if limited != total-dailyMax {
		t.Errorf("limited = %d, want %d", limited, total-dailyMax)
	}

	var rows int
	if err := st.pool.QueryRow(ctx, "SELECT count(*) FROM shares").Scan(&rows); err != nil {
		t.Fatalf("count shares: %v", err)
	}
	if rows != dailyMax {
		t.Errorf("shares rows = %d, want %d", rows, dailyMax)
	}
}
