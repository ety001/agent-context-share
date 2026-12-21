// Package store manages the PostgreSQL connection pool. Schema migrations
// and share queries are introduced by the data-layer change.
package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps the pgx connection pool and satisfies the api.DBPinger
// interface used by the readiness probe.
type Store struct {
	pool *pgxpool.Pool
}

// New creates a connection pool for databaseURL and verifies connectivity
// with a ping. The pool is closed before returning on failure.
func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Ping verifies database connectivity with SELECT 1.
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.pool == nil {
		return errors.New("database pool is not initialized")
	}
	_, err := s.pool.Exec(ctx, "SELECT 1")
	return err
}

// Close releases all pool resources.
func (s *Store) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}
