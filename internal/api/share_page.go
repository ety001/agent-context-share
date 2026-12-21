package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ety001/agent-context-share/internal/store"
	"github.com/ety001/agent-context-share/internal/web"
)

// sharePage handles GET /share/{id}: the SPA entry point with the share
// meta injected into the HTML head. Missing, expired or failed lookups
// inject only the generic title — the frontend still renders the 404/410
// copy itself from the API response.
func (a *api) sharePage(w http.ResponseWriter, r *http.Request) {
	a.web.ShareIndex(w, r, a.shareMeta(r.Context(), r.PathValue("id")))
}

// shareMeta looks the share up for meta injection and returns nil whenever
// no facts are available: invalid id shape, missing database, unknown or
// expired share, or a store error (internal failures are logged like any
// other store error).
func (a *api) shareMeta(ctx context.Context, id string) *web.ShareMeta {
	if a.db == nil || !isValidShareID(id) {
		return nil
	}
	share, err := a.db.GetShare(ctx, id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && !errors.Is(err, store.ErrExpired) {
			a.log.Error("share page lookup failed", slog.String("error", err.Error()))
		}
		return nil
	}
	return web.NewShareMeta(share.Title, share.Content, a.cfg.BaseURL+"/share/"+share.ID)
}
