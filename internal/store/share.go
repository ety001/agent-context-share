package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Sentinel errors returned by GetShare.
var (
	ErrNotFound = errors.New("share not found")
	ErrExpired  = errors.New("share expired")
)

// RateLimitScope identifies the counter that rejected a creation.
type RateLimitScope string

const (
	// RateLimitIPHourly is the per-client-IP hourly counter.
	RateLimitIPHourly RateLimitScope = "ip_hourly"
	// RateLimitDailyGlobal is the global per-UTC-day counter.
	RateLimitDailyGlobal RateLimitScope = "daily_global"
)

// RateLimitError reports a creation rejected by a rate counter. The creation
// transaction is rolled back, so rejected requests consume no quota.
type RateLimitError struct {
	Scope      RateLimitScope
	RetryAfter time.Duration // time left until the exhausted bucket resets
}

// Error implements the error interface.
func (e *RateLimitError) Error() string {
	return fmt.Sprintf("rate limit exceeded (scope=%s, retry_after=%s)", e.Scope, e.RetryAfter.Truncate(time.Second))
}

// Share is a stored share.
type Share struct {
	ID        string
	Title     string
	Content   string
	CreatedAt time.Time
	ExpiresAt time.Time
}

// CreateShareInput carries everything needed to insert a share atomically.
// Content and Title are final (already validated and derived by the caller);
// IPHash is the keyed hash of the client IP, never the raw address.
type CreateShareInput struct {
	Content     string
	Title       string
	IPHash      string
	TTL         time.Duration
	IPHourlyMax int
	DailyMax    int
}

// maxIDAttempts bounds the retries with a fresh identifier when a share id
// collides on the primary key.
const maxIDAttempts = 3

// uniqueViolationCode is the PostgreSQL SQLSTATE for unique-constraint
// violations (kept literal to avoid another module dependency).
const uniqueViolationCode = "23505"

const (
	sqlIPHourlyBump = `INSERT INTO rate_ip_hourly (ip_hash, bucket, count)
VALUES ($1, $2, 1)
ON CONFLICT (ip_hash, bucket) DO UPDATE SET count = rate_ip_hourly.count + 1
WHERE rate_ip_hourly.count < $3
RETURNING count`

	sqlDailyBump = `INSERT INTO rate_daily (day, count)
VALUES ($1, 1)
ON CONFLICT (day) DO UPDATE SET count = rate_daily.count + 1
WHERE rate_daily.count < $2
RETURNING count`

	sqlInsertShare = `INSERT INTO shares (id, content, title, ip_hash, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)`
)

// CreateShare inserts a share while atomically consuming the per-IP hourly
// and global daily quotas in one transaction: the counters are bumped first,
// and any exhausted counter rolls the whole transaction back and returns a
// *RateLimitError, so rejected requests consume no quota. A share identifier
// collision retries with a fresh id, at most maxIDAttempts times.
func (s *Store) CreateShare(ctx context.Context, in CreateShareInput) (Share, error) {
	if s == nil || s.pool == nil {
		return Share{}, errors.New("database pool is not initialized")
	}

	// Timestamps are fixed client-side at microsecond precision so that
	// expires_at - created_at survives the timestamptz round trip exactly.
	now := time.Now().Truncate(time.Microsecond)

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Share{}, fmt.Errorf("begin create share: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1) Per-client-IP hourly counter.
	bucketStart := now.UTC().Truncate(time.Hour)
	var count int
	err = tx.QueryRow(ctx, sqlIPHourlyBump, in.IPHash, bucketStart, in.IPHourlyMax).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) {
		return Share{}, &RateLimitError{
			Scope:      RateLimitIPHourly,
			RetryAfter: bucketStart.Add(time.Hour).Sub(now),
		}
	}
	if err != nil {
		return Share{}, fmt.Errorf("count per-ip hourly: %w", err)
	}

	// 2) Global daily counter (UTC calendar day).
	y, m, d := now.UTC().Date()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	err = tx.QueryRow(ctx, sqlDailyBump, dayStart, in.DailyMax).Scan(&count)
	if errors.Is(err, pgx.ErrNoRows) {
		return Share{}, &RateLimitError{
			Scope:      RateLimitDailyGlobal,
			RetryAfter: dayStart.AddDate(0, 0, 1).Sub(now),
		}
	}
	if err != nil {
		return Share{}, fmt.Errorf("count daily global: %w", err)
	}

	// 3) The share itself; retry with a fresh id on primary-key collisions.
	expiresAt := now.Add(in.TTL)
	id := ""
	for attempt := 0; attempt < maxIDAttempts; attempt++ {
		id, err = newID()
		if err != nil {
			return Share{}, err
		}
		if err = insertShare(ctx, tx, id, in, now, expiresAt); err == nil {
			break
		}
		if !isUniqueViolation(err) {
			return Share{}, fmt.Errorf("insert share: %w", err)
		}
		id = ""
	}
	if id == "" {
		return Share{}, fmt.Errorf("insert share: id collision after %d attempts", maxIDAttempts)
	}

	if err := tx.Commit(ctx); err != nil {
		return Share{}, fmt.Errorf("commit create share: %w", err)
	}
	return Share{ID: id, Title: in.Title, Content: in.Content, CreatedAt: now, ExpiresAt: expiresAt}, nil
}

// insertShare inserts the share row inside a savepoint so a primary-key
// collision can be retried without aborting the surrounding transaction.
func insertShare(ctx context.Context, tx pgx.Tx, id string, in CreateShareInput, createdAt, expiresAt time.Time) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("savepoint: %w", err)
	}
	_, err = sp.Exec(ctx, sqlInsertShare, id, in.Content, in.Title, in.IPHash, createdAt, expiresAt)
	if err != nil {
		_ = sp.Rollback(ctx)
		return err
	}
	if err := sp.Commit(ctx); err != nil {
		return fmt.Errorf("release savepoint: %w", err)
	}
	return nil
}

// isUniqueViolation reports whether err is a PostgreSQL unique-constraint
// violation.
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolationCode
}

// GetShare returns the share with the given identifier. ErrNotFound is
// returned when no share exists; ErrExpired when it exists but its expiry
// has passed (the row may still be present until the sweeper removes it).
func (s *Store) GetShare(ctx context.Context, id string) (Share, error) {
	if s == nil || s.pool == nil {
		return Share{}, errors.New("database pool is not initialized")
	}

	var sh Share
	err := s.pool.QueryRow(ctx,
		"SELECT id, title, content, created_at, expires_at FROM shares WHERE id = $1", id,
	).Scan(&sh.ID, &sh.Title, &sh.Content, &sh.CreatedAt, &sh.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Share{}, ErrNotFound
	}
	if err != nil {
		return Share{}, fmt.Errorf("get share: %w", err)
	}
	if !sh.ExpiresAt.After(time.Now()) {
		return Share{}, ErrExpired
	}
	return sh, nil
}

// SweepResult reports how many rows each cleanup statement removed.
type SweepResult struct {
	Shares   int64 // expired shares deleted
	IPHourly int64 // per-IP hourly counters older than two hours deleted
	Daily    int64 // daily counters older than seven days deleted
}

// Sweep deletes expired shares, per-IP hourly counters older than two hours
// and daily counters older than seven days.
func (s *Store) Sweep(ctx context.Context) (SweepResult, error) {
	if s == nil || s.pool == nil {
		return SweepResult{}, errors.New("database pool is not initialized")
	}

	var res SweepResult
	steps := []struct {
		sql  string
		into *int64
	}{
		{"DELETE FROM shares WHERE expires_at <= now()", &res.Shares},
		{"DELETE FROM rate_ip_hourly WHERE bucket < now() - interval '2 hours'", &res.IPHourly},
		{"DELETE FROM rate_daily WHERE day < CURRENT_DATE - 7", &res.Daily},
	}
	for _, step := range steps {
		tag, err := s.pool.Exec(ctx, step.sql)
		if err != nil {
			return SweepResult{}, fmt.Errorf("sweep: %w", err)
		}
		*step.into = tag.RowsAffected()
	}
	return res, nil
}
