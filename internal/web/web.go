// Package web serves the embedded frontend build (web/dist): the SPA entry
// point with fallback routing for client-side paths, hashed build assets
// with immutable caching, and the /ga.js analytics bootstrap generated from
// configuration. The frontend itself is built by pnpm (see web/); this
// package only embeds and serves the output.
package web

import (
	"bytes"
	_ "embed" // for the //go:embed ga.js.tmpl directive
	"io/fs"
	"net/http"
	"strings"
	"time"

	root "github.com/ety001/agent-context-share"
	"github.com/ety001/agent-context-share/internal/httpx"
)

// gaIDPlaceholder in the analytics bootstrap template is replaced with the
// configured measurement ID when analytics is enabled.
const gaIDPlaceholder = "__ACS_GA_ID__"

//go:embed ga.js.tmpl
var gaTemplate string

// Handler serves the embedded frontend build and the analytics bootstrap.
type Handler struct {
	dist   fs.FS
	assets fs.FS
	index  []byte
	// gaEnabled selects between the bootstrap script and the no-op script.
	gaEnabled        bool
	gaEnabledScript  []byte
	gaDisabledScript []byte
}

// New builds the handler from the embedded frontend build. A build without
// index.html (frontend not built yet) degrades gracefully: SPA routes answer
// 503 until the frontend is built.
func New(gaID string) *Handler {
	dist, err := fs.Sub(root.WebFS, "web/dist")
	if err != nil {
		// Impossible: the //go:embed directive guarantees the root exists.
		panic("web: embedded root web/dist missing: " + err.Error())
	}
	return newHandler(dist, gaID)
}

// NewFromFS builds the handler from an explicit build-output filesystem. It
// exists so tests can inject synthetic build output instead of depending on
// the state of web/dist; production wiring uses New.
func NewFromFS(dist fs.FS, gaID string) *Handler {
	return newHandler(dist, gaID)
}

// newHandler builds the handler from an arbitrary dist FS. It exists so
// tests can inject synthetic build output instead of depending on the state
// of web/dist.
func newHandler(dist fs.FS, gaID string) *Handler {
	index, _ := fs.ReadFile(dist, "index.html")
	assets, _ := fs.Sub(dist, "assets")
	script := strings.ReplaceAll(gaTemplate, gaIDPlaceholder, gaID)
	return &Handler{
		dist:             dist,
		assets:           assets,
		index:            index,
		gaEnabled:        strings.TrimSpace(gaID) != "",
		gaEnabledScript:  []byte(script),
		gaDisabledScript: []byte("// Analytics is disabled: no measurement ID is configured.\n"),
	}
}

// ServeHTTP serves the SPA entry point for all client-side routes. Files
// that exist in the build output root (favicon, robots.txt) are served
// first; everything else falls back to index.html for the client router.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.getMethod(w, r) {
		return
	}
	if name := strings.TrimPrefix(r.URL.Path, "/"); name != "" && fs.ValidPath(name) {
		if h.serveDistFile(w, r, name) {
			return
		}
	}
	h.serveIndex(w)
}

// Assets serves the hashed build assets with a one-year immutable cache.
// Unknown asset names 404 instead of falling back to the SPA so a broken
// asset URL stays visible.
func (h *Handler) Assets() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !h.getMethod(w, r) {
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/assets/")
		if name == "" || !fs.ValidPath(name) || h.assets == nil {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(h.assets, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", httpx.CacheControlImmutable)
		w.Header().Set("Content-Type", contentType(name))
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	})
}

// GA serves the analytics bootstrap at /ga.js. With a measurement ID
// configured it returns the generated gtag bootstrap; otherwise a no-op
// script, so the same index.html works with and without analytics and no
// measurement ID is ever baked into the build output.
func (h *Handler) GA(w http.ResponseWriter, r *http.Request) {
	if !h.getMethod(w, r) {
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", httpx.CacheControlNoCache)
	if h.gaEnabled {
		_, _ = w.Write(h.gaEnabledScript)
		return
	}
	_, _ = w.Write(h.gaDisabledScript)
}

// getMethod accepts GET and HEAD (the Go server strips the body of HEAD
// responses itself) and rejects everything else with a 405.
func (h *Handler) getMethod(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	w.Header().Set("Allow", http.MethodGet)
	httpx.WriteJSON(w, http.StatusMethodNotAllowed, httpx.ErrorBody{
		Error:   "method_not_allowed",
		Message: "method not allowed, use GET",
	})
	return false
}

// serveDistFile writes one file from the build output root and reports
// whether it existed. index.html and the assets directory are excluded:
// index.html belongs to serveIndex and assets have their own handler.
func (h *Handler) serveDistFile(w http.ResponseWriter, r *http.Request, name string) bool {
	if name == "index.html" || strings.HasPrefix(name, "assets/") {
		return false
	}
	data, err := fs.ReadFile(h.dist, name)
	if err != nil {
		return false
	}
	w.Header().Set("Content-Type", contentType(name))
	w.Header().Set("Cache-Control", httpx.CacheControlNoCache)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
	return true
}

// serveIndex writes the SPA entry point with the HTML cache policy. When the
// frontend has not been built, it answers 503 so the missing build is
// visible instead of serving an empty page.
func (h *Handler) serveIndex(w http.ResponseWriter) {
	if len(h.index) == 0 {
		http.Error(w, "frontend build missing (run: make web-build)", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", httpx.CacheControlNoCache)
	_, _ = w.Write(h.index)
}

// contentType maps build output names to response content types. The map
// covers the Vite output set explicitly so responses do not depend on the
// host MIME database (the runtime image is distroless).
func contentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".html"):
		return "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".mjs"):
		return "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		return "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".json"), strings.HasSuffix(name, ".map"):
		return "application/json"
	case strings.HasSuffix(name, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(name, ".txt"):
		return "text/plain; charset=utf-8"
	case strings.HasSuffix(name, ".woff2"):
		return "font/woff2"
	case strings.HasSuffix(name, ".woff"):
		return "font/woff"
	default:
		return "application/octet-stream"
	}
}
