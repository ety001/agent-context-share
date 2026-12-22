package web

import (
	"html"
	"net/http"
	"strings"

	"github.com/ety001/agent-context-share/internal/httpx"
)

// genericShareTitle is injected for /share/{id} requests that have no share
// facts (unknown, expired, or failed lookup); the page body still renders
// the 404/410 copy from the API response.
const genericShareTitle = "Agent Context Share"

// shareDescriptionRunes bounds the og:description injected into the
// /share/{id} head: the first 150 characters of the folded content.
const shareDescriptionRunes = 150

// ShareMeta carries the share facts used to build the /share/{id} head block.
type ShareMeta struct {
	Title       string
	Description string
	URL         string
}

// NewShareMeta builds the meta for an existing share. The description is the
// content with whitespace runs folded to single spaces, truncated to the
// description limit.
func NewShareMeta(title, content, url string) *ShareMeta {
	return &ShareMeta{
		Title:       title,
		Description: FoldDescription(content, shareDescriptionRunes),
		URL:         url,
	}
}

// FoldDescription collapses whitespace (including newlines and tabs) to
// single spaces and truncates to maxRunes runes, respecting rune boundaries.
func FoldDescription(content string, maxRunes int) string {
	folded := strings.Join(strings.Fields(content), " ")
	runes := []rune(folded)
	if maxRunes > 0 && len(runes) > maxRunes {
		runes = runes[:maxRunes]
	}
	return strings.TrimSpace(string(runes))
}

// ShareIndex serves the SPA entry point for GET /share/{id} with the share
// meta injected into the HTML head. Unlike the plain SPA fallback the route
// is never cached: every view re-resolves the share.
func (h *Handler) ShareIndex(w http.ResponseWriter, r *http.Request, meta *ShareMeta) {
	if !h.getMethod(w, r) {
		return
	}
	if len(h.index) == 0 {
		http.Error(w, "frontend build missing (run: make web-build)", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", httpx.CacheControlNoStore)
	_, _ = w.Write([]byte(injectHeadMeta(string(h.index), headMetaHTML(meta))))
}

// headMetaHTML renders the escaped head block for a share page: title,
// og:title, og:description, og:url, og:type and the canonical link. A nil
// meta (share missing, expired, or the store failed) yields only the generic
// title.
func headMetaHTML(meta *ShareMeta) string {
	if meta == nil {
		return "<title>" + html.EscapeString(genericShareTitle) + "</title>"
	}
	title := html.EscapeString(meta.Title)
	url := html.EscapeString(meta.URL)
	var b strings.Builder
	b.WriteString("<title>")
	b.WriteString(title)
	b.WriteString("</title>")
	b.WriteString(`<meta property="og:title" content="`)
	b.WriteString(title)
	b.WriteString(`">`)
	if description := html.EscapeString(meta.Description); description != "" {
		b.WriteString(`<meta property="og:description" content="`)
		b.WriteString(description)
		b.WriteString(`">`)
	}
	b.WriteString(`<meta property="og:url" content="`)
	b.WriteString(url)
	b.WriteString(`">`)
	b.WriteString(`<meta property="og:type" content="article">`)
	b.WriteString(`<link rel="canonical" href="`)
	b.WriteString(url)
	b.WriteString(`">`)
	return b.String()
}

// injectHeadMeta replaces the page's <title> element with the meta block,
// keeping the block inside <head>. A build without a title element
// (unexpected but tolerated) gets the block inserted before </head>, or
// prepended as a last resort.
func injectHeadMeta(page, block string) string {
	const closeTag = "</title>"
	if start := strings.Index(page, "<title>"); start >= 0 {
		if end := strings.Index(page[start:], closeTag); end >= 0 {
			return page[:start] + block + page[start+end+len(closeTag):]
		}
	}
	if end := strings.Index(page, "</head>"); end >= 0 {
		return page[:end] + block + page[end:]
	}
	return block + page
}
