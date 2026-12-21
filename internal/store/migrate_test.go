package store

import (
	"testing"
)

// TestVersionOf covers migration file name parsing.
func TestVersionOf(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		want    int
		wantErr bool
	}{
		{"first migration", "0001_init.sql", 1, false},
		{"later migration", "0012_add_index.sql", 12, false},
		{"no version prefix", "init.sql", 0, true},
		{"non numeric prefix", "0abc_init.sql", 0, true},
		{"zero version", "0000_init.sql", 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := versionOf(tc.file)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("versionOf(%q) = %d, want an error", tc.file, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("versionOf(%q): %v", tc.file, err)
			}
			if got != tc.want {
				t.Errorf("versionOf(%q) = %d, want %d", tc.file, got, tc.want)
			}
		})
	}
}
