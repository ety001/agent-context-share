package store

import (
	"strings"
	"testing"
)

// TestDeriveTitle covers the title derivation rules.
func TestDeriveTitle(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{"atx heading", "# Hello World\n\nbody", "Hello World"},
		{"deeper atx heading with closing sequence", "## Pinned section ##\n", "Pinned section"},
		{"heading after prose", "intro line\n\n# The Real Title\n", "The Real Title"},
		{"no heading falls back to first non-empty line", "\n\njust a line\nsecond line", "just a line"},
		{"hash without space is not a heading", "#tag thing\nnext", "#tag thing"},
		{"bare hashes are not a heading", "###\nfirst line", "###"},
		{"seven hashes are not a heading", "####### deep\nnext", "####### deep"},
		{"empty content", "", ""},
		{"whitespace only", "  \n\t\n", ""},
		{"capped at 200 runes", strings.Repeat("汉", 250), strings.Repeat("汉", 200)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveTitle(tc.content); got != tc.want {
				t.Errorf("DeriveTitle(%q) = %q, want %q", tc.content, got, tc.want)
			}
		})
	}
}
