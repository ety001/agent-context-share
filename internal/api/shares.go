package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ety001/agent-context-share/internal/httpx"
	"github.com/ety001/agent-context-share/internal/ratelimit"
	"github.com/ety001/agent-context-share/internal/store"
)

// bodyOverheadBytes is the request-body slack on top of the content limit,
// covering JSON envelope and escaping overhead.
const bodyOverheadBytes = 16 * 1024

// createShareResponse is the 201 body of POST /api/shares.
type createShareResponse struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// shareResponse is the 200 body of GET /api/shares/{id}.
type shareResponse struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	URL       string    `json:"url"`
}

// rateLimitBody is the 429 body with rate-limit semantics attached.
type rateLimitBody struct {
	Error      string `json:"error"`
	Message    string `json:"message"`
	Scope      string `json:"scope"`
	RetryAfter int    `json:"retry_after"`
}

// sharesCollection routes /api/shares: POST creates a share, everything else
// is rejected with 405.
func (a *api) sharesCollection(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	a.createShare(w, r)
}

// sharesItem routes /api/shares/{id}: GET reads a share, everything else is
// rejected with 405.
func (a *api) sharesItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	a.readShare(w, r)
}

// createShare handles POST /api/shares. Two body forms are accepted:
// application/json ({"content", "title"}) and raw text/markdown or
// text/plain where the whole body is the content and the title is derived.
func (a *api) createShare(w http.ResponseWriter, r *http.Request) {
	mediaType, err := shareMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type",
			"unsupported media type, use application/json or text/markdown")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, int64(a.cfg.MaxContentBytes)+bodyOverheadBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "content_too_large",
				"content exceeds the maximum size")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_request", "could not read request body")
		return
	}
	if !utf8.Valid(raw) {
		writeError(w, http.StatusBadRequest, "invalid_request", "request body is not valid UTF-8")
		return
	}

	var content, title string
	switch mediaType {
	case "application/json":
		content, title, err = parseJSONShare(raw)
	default: // text/markdown or text/plain: the whole body is the content
		content, title = string(raw), ""
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if strings.TrimSpace(content) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "content is required")
		return
	}
	if len(content) > a.cfg.MaxContentBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "content_too_large",
			"content exceeds the maximum size")
		return
	}
	if title == "" {
		title = store.DeriveTitle(content)
	}

	if a.db == nil {
		unavailable(w, "database not configured")
		return
	}

	share, err := a.db.CreateShare(r.Context(), store.CreateShareInput{
		Content:     content,
		Title:       title,
		IPHash:      a.hashIP(httpx.ClientIP(r.Context())),
		TTL:         a.cfg.ShareTTL,
		IPHourlyMax: a.cfg.IPHourlyMax,
		DailyMax:    a.cfg.DailyMax,
	})
	if err != nil {
		if limited, ok := ratelimit.FromError(err); ok {
			w.Header().Set("Retry-After", strconv.Itoa(limited.RetryAfter))
			httpx.WriteJSON(w, http.StatusTooManyRequests, rateLimitBody{
				Error:      "rate_limited",
				Message:    limited.Message,
				Scope:      limited.Scope,
				RetryAfter: limited.RetryAfter,
			})
			return
		}
		a.log.Error("create share failed", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, createShareResponse{
		ID:        share.ID,
		URL:       a.cfg.BaseURL + "/share/" + share.ID,
		Title:     share.Title,
		CreatedAt: share.CreatedAt,
		ExpiresAt: share.ExpiresAt,
	})
}

// readShare handles GET /api/shares/{id}: 200 for an active share, 410 for
// an expired one and 404 for an unknown or cleaned-up identifier.
func (a *api) readShare(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isValidShareID(id) {
		writeError(w, http.StatusNotFound, "not_found", "share not found")
		return
	}
	if a.db == nil {
		unavailable(w, "database not configured")
		return
	}

	share, err := a.db.GetShare(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "share not found")
		return
	case errors.Is(err, store.ErrExpired):
		writeError(w, http.StatusGone, "expired", "this share has expired")
		return
	case err != nil:
		a.log.Error("get share failed", slog.String("error", err.Error()))
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		return
	}

	httpx.WriteJSON(w, http.StatusOK, shareResponse{
		ID:        share.ID,
		Title:     share.Title,
		Content:   share.Content,
		CreatedAt: share.CreatedAt,
		ExpiresAt: share.ExpiresAt,
		URL:       a.cfg.BaseURL + "/share/" + share.ID,
	})
}

// shareMediaType parses a Content-Type header and validates it against the
// two accepted share body forms.
func shareMediaType(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", errors.New("missing Content-Type")
	}
	mediaType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return "", errors.New("malformed Content-Type")
	}
	switch mediaType {
	case "application/json", "text/markdown", "text/plain":
		return mediaType, nil
	default:
		return "", errors.New("unsupported media type")
	}
}

// parseJSONShare decodes the JSON share form: content is required, an
// optional title must not exceed store.MaxTitleRunes.
func parseJSONShare(raw []byte) (content, title string, err error) {
	var payload struct {
		Content *string `json:"content"`
		Title   *string `json:"title"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", "", errors.New("malformed JSON body")
	}
	if payload.Content == nil || strings.TrimSpace(*payload.Content) == "" {
		return "", "", errors.New("content is required")
	}
	content = *payload.Content
	if payload.Title != nil {
		title = strings.TrimSpace(*payload.Title)
		if utf8.RuneCountInString(title) > store.MaxTitleRunes {
			return "", "", fmt.Errorf("title exceeds %d runes", store.MaxTitleRunes)
		}
	}
	return content, title, nil
}

// isValidShareID reports whether id has the canonical 8-character base62
// shape; anything else cannot exist and is answered with 404.
func isValidShareID(id string) bool {
	if len(id) != 8 {
		return false
	}
	for _, c := range id {
		switch {
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		default:
			return false
		}
	}
	return true
}

// writeError writes the unified JSON error body.
func writeError(w http.ResponseWriter, status int, code, message string) {
	httpx.WriteJSON(w, status, httpx.ErrorBody{Error: code, Message: message})
}
