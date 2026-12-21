// Package api wires the HTTP routes and handlers of the service onto the
// httpx middleware stack. Share endpoints are placeholders in this stage.
package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ety001/agent-context-share/internal/config"
	"github.com/ety001/agent-context-share/internal/httpx"
)

// DBPinger is the database health-check capability the API depends on.
type DBPinger interface {
	Ping(ctx context.Context) error
}

// readyzPingTimeout bounds the database round trip of the readiness probe.
const readyzPingTimeout = 3 * time.Second

// New builds the complete handler chain: routes wrapped with client IP
// resolution, request logging, security headers and panic recovery.
func New(cfg *config.Config, db DBPinger, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", health)
	mux.HandleFunc("/readyz", ready(db, log))
	mux.HandleFunc("/api/shares", sharesCollection)
	mux.HandleFunc("/api/shares/{id}", sharesItem)
	mux.HandleFunc("/api/", apiNotFound)

	hashIP := func(ip string) string { return httpx.HashIP(cfg.IPHashKey, ip) }

	var h http.Handler = mux
	h = httpx.Recover(log)(h)
	h = httpx.SecurityHeaders(cfg.GAID, cfg.HSTS)(h)
	h = httpx.RequestLogger(log, hashIP)(h)
	h = httpx.ResolveClientIP(cfg.TrustedProxies, cfg.ClientIPHeader)(h)
	return h
}

// health handles GET /healthz: a liveness probe that never touches the
// database.
func health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ready handles GET /readyz: a readiness probe that checks the database.
func ready(db DBPinger, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w, http.MethodGet)
			return
		}
		if db == nil {
			unavailable(w, "database not configured")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), readyzPingTimeout)
		defer cancel()
		if err := db.Ping(ctx); err != nil {
			log.Warn("readyz database ping failed", slog.String("error", err.Error()))
			unavailable(w, "database unavailable")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// sharesCollection handles /api/shares. Creation is implemented by the
// data-layer change; other methods are rejected.
func sharesCollection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		notImplemented(w)
	default:
		methodNotAllowed(w, http.MethodPost)
	}
}

// sharesItem handles /api/shares/{id}. Reading a share is implemented by the
// data-layer change; other methods are rejected.
func sharesItem(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		notImplemented(w)
	default:
		methodNotAllowed(w, http.MethodGet)
	}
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

// notImplemented writes the 501 placeholder answer of share endpoints.
func notImplemented(w http.ResponseWriter) {
	httpx.WriteJSON(w, http.StatusNotImplemented, httpx.ErrorBody{
		Error:   "not_implemented",
		Message: "share endpoints are not implemented yet",
	})
}

// unavailable writes a 503 for a failed readiness check.
func unavailable(w http.ResponseWriter, message string) {
	httpx.WriteJSON(w, http.StatusServiceUnavailable, httpx.ErrorBody{
		Error:   "unavailable",
		Message: message,
	})
}
