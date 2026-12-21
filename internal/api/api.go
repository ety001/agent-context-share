// Package api wires the HTTP routes and handlers of the service onto the
// httpx middleware stack.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ety001/agent-context-share/internal/config"
	"github.com/ety001/agent-context-share/internal/httpx"
	"github.com/ety001/agent-context-share/internal/skill"
	"github.com/ety001/agent-context-share/internal/store"
	"github.com/ety001/agent-context-share/internal/web"
)

// DBPinger is the database health-check capability used by the readiness probe.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// ShareStore is the data capability the share endpoints depend on. It is
// satisfied by *store.Store; tests supply stubs.
type ShareStore interface {
	DBPinger
	CreateShare(ctx context.Context, in store.CreateShareInput) (store.Share, error)
	GetShare(ctx context.Context, id string) (store.Share, error)
}

// readyzPingTimeout bounds the database round trip of the readiness probe.
const readyzPingTimeout = 3 * time.Second

// api bundles the dependencies shared by the route handlers.
type api struct {
	cfg    *config.Config
	db     ShareStore
	log    *slog.Logger
	hashIP func(string) string
	web    *web.Handler
}

// New builds the complete handler chain: routes wrapped with client IP
// resolution, request logging, security headers and panic recovery.
func New(cfg *config.Config, db ShareStore, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}

	a := &api{cfg: cfg, db: db, log: log}
	a.hashIP = func(ip string) string { return httpx.HashIP(cfg.IPHashKey, ip) }
	a.web = web.New(cfg.GAID)

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", a.health)
	mux.HandleFunc("/readyz", a.ready)
	mux.HandleFunc("/api/site", a.site)
	mux.HandleFunc("/api/shares", a.sharesCollection)
	mux.HandleFunc("/api/shares/{id}", a.sharesItem)
	mux.HandleFunc("/api/", apiNotFound)
	mux.Handle("/skill/", skill.New(cfg.BaseURL))
	mux.HandleFunc("/share/{id}", a.sharePage)
	mux.Handle("/assets/", a.web.Assets())
	mux.HandleFunc("/ga.js", a.web.GA)
	mux.Handle("/", a.web)

	var h http.Handler = mux
	h = httpx.Recover(log)(h)
	h = httpx.SecurityHeaders(cfg.GAID, cfg.HSTS)(h)
	h = httpx.RequestLogger(log, a.hashIP)(h)
	h = httpx.ResolveClientIP(cfg.TrustedProxies, cfg.ClientIPHeader)(h)
	return h
}

// health handles GET /healthz: a liveness probe that never touches the
// database.
func (a *api) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ready handles GET /readyz: a readiness probe that checks the database.
func (a *api) ready(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if a.db == nil {
		unavailable(w, "database not configured")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), readyzPingTimeout)
	defer cancel()
	if err := a.db.Ping(ctx); err != nil {
		a.log.Warn("readyz database ping failed", slog.String("error", err.Error()))
		unavailable(w, "database unavailable")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// apiNotFound answers unknown /api/ paths with the unified error body.
func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusNotFound, httpx.ErrorBody{
		Error:   "not_found",
		Message: "unknown API endpoint",
	})
}

// methodNotAllowed writes a 405 with the allowed method.
func methodNotAllowed(w http.ResponseWriter, allow string) {
	w.Header().Set("Allow", allow)
	httpx.WriteJSON(w, http.StatusMethodNotAllowed, httpx.ErrorBody{
		Error:   "method_not_allowed",
		Message: "method not allowed, use " + allow,
	})
}

// unavailable writes a 503 for a failed readiness check or a missing store.
func unavailable(w http.ResponseWriter, message string) {
	httpx.WriteJSON(w, http.StatusServiceUnavailable, httpx.ErrorBody{
		Error:   "unavailable",
		Message: message,
	})
}
