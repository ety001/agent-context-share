package store

import (
	"strings"
	"testing"
)

// TestNewIDShape verifies length, alphabet and uniqueness of generated ids.
func TestNewIDShape(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for i := 0; i < 1000; i++ {
		id, err := newID()
		if err != nil {
			t.Fatalf("newID: %v", err)
		}
		if len(id) != idLength {
			t.Fatalf("id length = %d, want %d", len(id), idLength)
		}
		for _, c := range id {
			if !strings.ContainsRune(idAlphabet, c) {
				t.Fatalf("id %q contains character %q outside the base62 alphabet", id, c)
			}
		}
		if seen[id] {
			t.Fatalf("duplicate id %q generated", id)
		}
		seen[id] = true
	}
}
