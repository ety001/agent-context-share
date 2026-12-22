// Package httpx provides the HTTP middleware stack of the service: security
// headers, client IP resolution, request logging, panic recovery and the
// hardened http.Server constructor.
package httpx

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"runtime/debug"
	"strings"
	"time"
)

// ctxKey unexported key type for the client IP stored in request contexts.
type ctxKey struct{}

// Cache-control policies emitted by the service. Every policy carries
// no-transform so CDN edges must not rewrite response bodies in transit:
// with this directive present, Cloudflare suppresses its response
// rewriting features (JavaScript Detections would inject an inline script
// the CSP deliberately forbids; Rocket Loader, email obfuscation and
// similar edge features rewrite HTML the same way). Serving the exact
// bytes the application produced is part of the security posture, not a
// caching detail.
const (
	// CacheControlNoCache: entry pages (index, SPA fallback, /ga.js) may be
	// stored but must be revalidated before every use.
	CacheControlNoCache = "no-cache, no-transform"
	// CacheControlNoStore: API answers, health probes and the share page
	// carry per-request facts and must never be cached anywhere.
	CacheControlNoStore = "no-store, no-transform"
	// CacheControlImmutable: hashed build assets are content-addressed and
	// cached for a year; no-transform only forbids edge rewriting and does
	// not weaken the cache.
	CacheControlImmutable = "public, max-age=31536000, immutable, no-transform"
)

// SecurityHeaders returns middleware that sets the security header set on
// every response. GA-related CSP directives appear only when gaID is set;
// HSTS is emitted only when hsts is true (https base URL).
func SecurityHeaders(gaID string, hsts bool) func(http.Handler) http.Handler {
	csp := buildCSP(gaID)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", csp)
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
			h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			h.Set("Cross-Origin-Resource-Policy", "same-origin")
			next.ServeHTTP(w, r)
		})
	}
}

// buildCSP renders the Content-Security-Policy value. Analytics domains are
// included only when a GA measurement ID is configured. The Cloudflare Web
// Analytics domains are always allowed: the beacon is injected by the CDN
// edge (a zone-level setting independent of this service's GA
// configuration), so the CSP must admit it in both GA modes. script-src
// must never gain 'unsafe-inline' or 'strict-dynamic' - the service ships
// no inline scripts by design.
func buildCSP(gaID string) string {
	scriptSrc := "'self' https://static.cloudflareinsights.com"
	connectSrc := "'self' https://cloudflareinsights.com"
	if strings.TrimSpace(gaID) != "" {
		scriptSrc += " https://www.googletagmanager.com https://www.google-analytics.com"
		connectSrc += " https://www.google-analytics.com https://region1.google-analytics.com https://stats.g.doubleclick.net"
	}

	var b strings.Builder
	b.WriteString("default-src 'self'; ")
	b.WriteString("script-src " + scriptSrc + "; ")
	b.WriteString("style-src 'self' 'unsafe-inline'; ")
	b.WriteString("img-src 'self' data: https:; ")
	b.WriteString("font-src 'self' data:; ")
	b.WriteString("connect-src " + connectSrc + "; ")
	if strings.TrimSpace(gaID) != "" {
		b.WriteString("frame-src https://www.googletagmanager.com; ")
	}
	b.WriteString("object-src 'none'; ")
	b.WriteString("base-uri 'none'; ")
	b.WriteString("form-action 'self'; ")
	b.WriteString("frame-ancestors 'none'")
	return b.String()
}

// ResolveClientIP returns middleware that stores the resolved client IP in
// the request context. The configured header (first value) is honored only
// when the immediate peer address falls inside one of the trusted proxy
// networks; every other request uses its peer address, so spoofed forwarded
// headers cannot bypass IP-based limits.
func ResolveClientIP(trusted []*net.IPNet, header string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := peerIP(r.RemoteAddr)
			if ip != "" && containsIP(trusted, ip) {
				if forwarded := firstForwardedIP(r.Header.Get(header)); forwarded != "" {
					ip = forwarded
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, ip)))
		})
	}
}

// ClientIP returns the client IP resolved by the ResolveClientIP middleware,
// or an empty string when it did not run.
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(ctxKey{}).(string)
	return ip
}

// peerIP extracts the IP part of a host:port peer address.
func peerIP(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return "" // malformed peer address
	}
	parsed, err := netip.ParseAddr(host)
	if err != nil {
		return ""
	}
	return parsed.String()
}

// containsIP reports whether ip falls inside any of the networks.
func containsIP(networks []*net.IPNet, ip string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	for _, n := range networks {
		if n.Contains(parsed) {
			return true
		}
	}
	return false
}

// firstForwardedIP returns the first value of a forwarded-header string,
// ignoring any port suffix. It returns an empty string when the value is
// missing or not a valid IP.
func firstForwardedIP(value string) string {
	for _, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if host, _, err := net.SplitHostPort(part); err == nil {
			part = host
		}
		parsed, err := netip.ParseAddr(part)
		if err != nil {
			return ""
		}
		return parsed.String()
	}
	return ""
}

// HashIP returns the keyed hash used for storage and logging: the first 16
// hex characters of the HMAC-SHA256 of the IP. Raw IP addresses are never
// stored or logged.
func HashIP(key []byte, ip string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(ip))
	return hex.EncodeToString(mac.Sum(nil))[:16]
}

// RequestLogger returns middleware that emits one JSON log line per request
// with method, path, status, duration, written bytes and the first 8
// characters of the hashed client IP. hashIP may be nil to log without IP
// information.
func RequestLogger(log *slog.Logger, hashIP func(string) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			cw := &captureWriter{ResponseWriter: w}
			defer func() {
				ipHash := ""
				if hashIP != nil {
					if ip := ClientIP(r.Context()); ip != "" {
						ipHash = hashIP(ip)[:8]
					}
				}
				status := cw.status
				if status == 0 {
					status = http.StatusOK
				}
				log.LogAttrs(context.Background(), slog.LevelInfo, "request",
					slog.String("method", r.Method),
					slog.String("path", r.URL.Path),
					slog.Int("status", status),
					slog.Int64("duration_ms", time.Since(start).Milliseconds()),
					slog.Int("bytes", cw.bytes),
					slog.String("ip_hash", ipHash),
				)
			}()
			next.ServeHTTP(cw, r)
		})
	}
}

// captureWriter records the status code and the number of bytes written.
type captureWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *captureWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *captureWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

// Recover returns middleware that converts panics from downstream handlers
// into logged 500 responses with a JSON body.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic recovered",
						slog.String("method", r.Method),
						slog.String("path", r.URL.Path),
						slog.String("error", fmt.Sprint(rec)),
						slog.String("stack", string(debug.Stack())),
					)
					writeJSON(w, http.StatusInternalServerError, ErrorBody{
						Error:   "internal_error",
						Message: "internal server error",
					})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// errorBody is the unified JSON error shape of the API.
type errorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// writeJSON writes v as a JSON response that is never cached or rewritten.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", CacheControlNoStore)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ErrorBody is the unified JSON error shape of the API.
type ErrorBody struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// WriteJSON writes v as a JSON response with Cache-Control: no-store, no-transform.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	writeJSON(w, status, v)
}

// NewServer builds the http.Server with the fixed timeout budget.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1 MiB
	}
}
