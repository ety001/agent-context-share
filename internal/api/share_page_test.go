package api

import (
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ety001/agent-context-share/internal/store"
	"github.com/ety001/agent-context-share/internal/web"
)

// sharePageDist mirrors the synthetic build used by the web package tests:
// an index.html with the default title the share meta replaces.
func sharePageDist() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte("<!doctype html><html><head><title>Agent Context Share</title></head><body><div id=\"root\"></div></body></html>")},
		".gitkeep":   {Data: []byte("")},
	}
}

// metaHandler mounts only the /share/{id} route of an api wired with the
// synthetic build and the given store, so the tests do not depend on the
// state of the real embedded web/dist.
func metaHandler(st ShareStore) http.Handler {
	a := &api{cfg: testConfig(), db: st, log: discardLogger(), web: web.NewFromFS(sharePageDist(), "")}
	mux := http.NewServeMux()
	mux.HandleFunc("/share/{id}", a.sharePage)
	return mux
}

func TestSharePageInjectsMetaFromStore(t *testing.T) {
	st := &getStore{
		share: store.Share{
			ID:        "k3X9mQ2a",
			Title:     `Why <b>&"pgx`,
			Content:   "first line\n\nsecond line " + strings.Repeat("x", 200),
			CreatedAt: time.Date(2026, 12, 22, 4, 0, 0, 0, time.UTC),
			ExpiresAt: time.Date(2026, 12, 23, 4, 0, 0, 0, time.UTC),
		},
	}
	h := metaHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/share/k3X9mQ2a", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store, no-transform" {
		t.Fatalf("cache control = %q, want no-store, no-transform", cc)
	}
	if st.gotID != "k3X9mQ2a" {
		t.Fatalf("lookup id = %q, want k3X9mQ2a", st.gotID)
	}

	body := rec.Body.String()
	escapedTitle := html.EscapeString(`Why <b>&"pgx`)
	for _, want := range []string{
		"<title>" + escapedTitle + "</title>",
		`<meta property="og:title" content="` + escapedTitle + `">`,
		// The content's newlines are folded in og:description.
		`<meta property="og:description" content="first line second line `,
		`<meta property="og:type" content="article">`,
		`<link rel="canonical" href="http://localhost:8080/share/k3X9mQ2a">`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body misses %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "<b>") {
		t.Fatalf("unescaped markup leaked into the page: %s", body)
	}
}

func TestSharePageGenericTitleWhenShareUnavailable(t *testing.T) {
	cases := []struct {
		name string
		st   ShareStore
		id   string
	}{
		{name: "unknown id", st: &getStore{err: store.ErrNotFound}, id: "aaaaaaaa"},
		{name: "expired id", st: &getStore{err: store.ErrExpired}, id: "bbbbbbbb"},
		{name: "invalid id shape", st: &getStore{share: store.Share{ID: "short", Title: "x"}}, id: "short"},
		{name: "no database", st: nil, id: "cccccccc"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := metaHandler(tc.st)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/share/"+tc.id, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "<title>Agent Context Share</title>") {
				t.Fatalf("generic title missing: %s", body)
			}
			if strings.Contains(body, "og:") {
				t.Fatalf("share meta injected without share facts: %s", body)
			}
		})
	}
}

func TestSharePageStoreFailureIsGenericTitle(t *testing.T) {
	st := &getStore{err: errors.New("boom")}
	h := metaHandler(st)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/share/dddddddd", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "og:") {
		t.Fatalf("share meta injected on store failure: %s", rec.Body.String())
	}
}

func TestSharePageRejectsNonGet(t *testing.T) {
	h := metaHandler(&getStore{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/share/abcd1234", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
