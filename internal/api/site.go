package api

import (
	"net/http"

	"github.com/ety001/agent-context-share/internal/httpx"
)

// siteLimits is the limits block of the /api/site response, in seconds and
// bytes so the frontend needs no duration parsing.
type siteLimits struct {
	DailyMax        int `json:"daily_max"`
	IPHourlyMax     int `json:"ip_hourly_max"`
	ShareTTLSeconds int `json:"share_ttl_seconds"`
	MaxContentBytes int `json:"max_content_bytes"`
}

// siteResponse is the 200 body of GET /api/site.
type siteResponse struct {
	BaseURL   string     `json:"base_url"`
	GitHubURL string     `json:"github_url"`
	GAEnabled bool       `json:"ga_enabled"`
	Limits    siteLimits `json:"limits"`
}

// site handles GET /api/site: the site facts the frontend is rendered from
// (base URL, repository link, analytics flag, service limits). The frontend
// never hardcodes them, so every deployment domain and limit stays
// configuration-only.
func (a *api) site(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, siteResponse{
		BaseURL:   a.cfg.BaseURL,
		GitHubURL: a.cfg.GitHubURL,
		GAEnabled: a.cfg.GAID != "",
		Limits: siteLimits{
			DailyMax:        a.cfg.DailyMax,
			IPHourlyMax:     a.cfg.IPHourlyMax,
			ShareTTLSeconds: int(a.cfg.ShareTTL.Seconds()),
			MaxContentBytes: a.cfg.MaxContentBytes,
		},
	})
}
