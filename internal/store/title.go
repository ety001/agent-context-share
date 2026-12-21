package store

import (
	"strings"
	"unicode/utf8"
)

// MaxTitleRunes caps the stored share title length.
const MaxTitleRunes = 200

// DeriveTitle derives a share title from markdown content: the first ATX
// heading ("# xxx") wins, otherwise the first non-empty line is used. The
// result is truncated to MaxTitleRunes runes. Display-level truncation is the
// frontend's concern.
func DeriveTitle(content string) string {
	for _, line := range strings.Split(content, "\n") {
		if title, ok := atxHeading(line); ok {
			return truncateRunes(title, MaxTitleRunes)
		}
	}
	for _, line := range strings.Split(content, "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return truncateRunes(trimmed, MaxTitleRunes)
		}
	}
	return ""
}

// atxHeading returns the text of a line that is a non-empty ATX heading
// (1-6 leading "#" followed by whitespace), without the closing sequence.
func atxHeading(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	rest := strings.TrimLeft(trimmed, "#")
	if len(rest) == len(trimmed) || len(trimmed)-len(rest) > 6 {
		return "", false
	}
	if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
		return "", false
	}
	title := strings.TrimSpace(rest)
	title = strings.TrimSpace(strings.TrimRight(title, "#"))
	if title == "" {
		return "", false
	}
	return title, true
}

// truncateRunes limits s to limit runes.
func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit])
}
