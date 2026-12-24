package spa

import (
	"strings"
)

// indexFor is the HTML shell for a URL. Pages that need a per-app icon use a
// cached variant; everything else gets the plain shell.
func (h *Handler) indexFor(urlPath string) []byte {
	if app := h.artworkApp(urlPath); app != "" {
		return h.appIndex(app)
	}
	return h.index
}

//nolint:gochecknoglobals //read-only
var htmlEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;",
)

func htmlEscape(s string) string { return htmlEscaper.Replace(s) }
