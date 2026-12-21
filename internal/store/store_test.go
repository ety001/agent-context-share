package store

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestStoreIntegration exercises a real PostgreSQL connection. It runs only
// when ACS_TEST_DATABASE_URL is set (CI provides a service container; use
// the local compose database for manual runs).
func TestStoreIntegration(t *testing.T) {
	databaseURL := os.Getenv("ACS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("ACS_TEST_DATABASE_URL not set; skipping integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st, err := New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer st.Close()

	if err := st.Ping(ctx); err != nil {
		t.Errorf("Ping failed: %v", err)
	}

	st.Close()
	if err := st.Ping(ctx); err == nil {
		t.Error("Ping succeeded after Close")
	}
}

// TestNewRejectsInvalidURL checks connection failures surface as errors.
func TestNewRejectsInvalidURL(t *testing.T) {
	if _, err := New(context.Background(), "not-a-url"); err == nil {
		t.Fatal("New accepted an invalid database URL")
	}
}
