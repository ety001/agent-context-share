package web

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// shareDist is a synthetic frontend build whose index.html carries the
// default title element the share meta replaces.
func shareDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><head><title>Agent Context Share</title></head><body><div id=\"root\"></div></body></html>")},
		".gitkeep":   {Data: []byte("")},
	}
}

func getShare(t *testing.T, h *Handler, target string, meta *ShareMeta) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ShareIndex(rec, httptest.NewRequest(http.MethodGet, target, nil), meta)
	return rec
}

func TestShareIndexInjectsEscapedMeta(t *testing.T) {
	h := newHandler(shareDist(), "")
	meta := &ShareMeta{
		Title:       `Why <b>&"pgx`,
		Description: strings.Repeat("ab", 100), // 200 runes, truncates to 150
		URL:         "https://acs.example/share/k3X9mQ2a?a=1&b=2",
	}
	rec := getShare(t, h, "/share/k3X9mQ2a", meta)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("content type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store, no-transform" {
		t.Fatalf("cache control = %q, want no-store, no-transform", cc)
	}
	body := rec.Body.String()

	escapedTitle := html.EscapeString(`Why <b>&"pgx`)
	if strings.Contains(body, "<title>Agent Context Share</title>") {
		t.Fatalf("default title survived: %s", body)
	}
	for _, want := range []string{
		"<title>" + escapedTitle + "</title>",
		`<meta property="og:title" content="` + escapedTitle + `">`,
		`<meta property="og:description" content="` + html.EscapeString(meta.Description) + `">`,
		`<meta property="og:url" content="https://acs.example/share/k3X9mQ2a?a=1&amp;b=2">`,
		`<meta property="og:type" content="article">`,
		`<link rel="canonical" href="https://acs.example/share/k3X9mQ2a?a=1&amp;b=2">`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body misses %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<b>") {
		t.Fatalf("unescaped markup leaked into the page: %s", body)
	}
}

func TestShareIndexTruncatesDescription(t *testing.T) {
	h := newHandler(shareDist(), "")
	meta := &ShareMeta{
		Title:       "title",
		Description: FoldDescription(strings.Repeat("x", 200), shareDescriptionRunes),
		URL:         "https://acs.example/share/k3X9mQ2a",
	}
	rec := getShare(t, h, "/share/k3X9mQ2a", meta)
	body := rec.Body.String()
	start := strings.Index(body, `og:description" content="`)
	if start < 0 {
		t.Fatalf("og:description missing: %s", body)
	}
	rest := body[start+len(`og:description" content="`):]
	end := strings.Index(rest, `">`)
	if end < 0 {
		t.Fatalf("og:description unterminated: %s", body)
	}
	if got := len([]rune(rest[:end])); got != shareDescriptionRunes {
		t.Fatalf("og:description length = %d, want %d", got, shareDescriptionRunes)
	}
}

func TestFoldDescription(t *testing.T) {
	if got := FoldDescription("line one\nline  two\r\n\ttab", 150); got != "line one line two tab" {
		t.Fatalf("folded = %q", got)
	}
	if got := FoldDescription("", 150); got != "" {
		t.Fatalf("empty content folded = %q", got)
	}
	if got := FoldDescription(strings.Repeat("x", 200), 150); len([]rune(got)) != 150 {
		t.Fatalf("ascii truncation = %d runes", len([]rune(got)))
	}
	// Truncation must not split a multi-byte rune.
	if got := FoldDescription(strings.Repeat("世", 200), 150); len([]rune(got)) != 150 {
		t.Fatalf("rune truncation = %d runes", len([]rune(got)))
	}
}

func TestShareIndexGenericTitleWithoutMeta(t *testing.T) {
	h := newHandler(shareDist(), "")
	rec := getShare(t, h, "/share/zzzzzzzz", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Agent Context Share</title>") {
		t.Fatalf("generic title missing: %s", body)
	}
	if strings.Contains(body, "og:") || strings.Contains(body, "canonical") {
		t.Fatalf("share meta injected without share facts: %s", body)
	}
}

func TestShareIndexWithoutTitleElement(t *testing.T) {
	dist := fstest.MapFS{
		"index.html": {Data: []byte("<html><head></head><body></body></html>")},
	}
	h := newHandler(dist, "")
	meta := &ShareMeta{Title: "hello", URL: "https://acs.example/share/abcd1234"}
	rec := getShare(t, h, "/share/abcd1234", meta)
	body := rec.Body.String()
	title := strings.Index(body, "<title>hello</title>")
	headEnd := strings.Index(body, "</head>")
	if title < 0 || headEnd < 0 || title > headEnd {
		t.Fatalf("meta block not inside <head>: %s", body)
	}
}

func TestShareIndexMissingBuildReturns503(t *testing.T) {
	h := newHandler(fstest.MapFS{".gitkeep": {Data: []byte("")}}, "")
	rec := getShare(t, h, "/share/abcd1234", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestShareIndexRejectsNonGet(t *testing.T) {
	h := newHandler(shareDist(), "")
	rec := httptest.NewRecorder()
	h.ShareIndex(rec, httptest.NewRequest(http.MethodPost, "/share/abcd1234", nil), nil)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("allow = %q, want GET", allow)
	}
}
