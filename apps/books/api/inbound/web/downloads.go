package http

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"tools.xdoubleu.com/apps/books/api/internal/domain"
	"tools.xdoubleu.com/platform/api/gate"
)

// downloadRoutes mounts the authenticated Kobo Gateway asset stream under
// /{prefix}/kobo-gateway/downloads/{name}.
func (app *Handlers) downloadRoutes(prefix string, r *gate.Router) {
	r.Users().HandleFunc(
		"GET /"+prefix+"/kobo-gateway/downloads/{name}",
		app.downloadHandler,
	)
}

// downloadHandler streams the latest GitHub release asset Books resolved.
func (app *Handlers) downloadHandler(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !allowedUpdateAsset(name) {
		http.NotFound(w, r)
		return
	}
	if app.services.UpdateFeed == nil {
		http.Error(w, "update downloads are not configured", http.StatusServiceUnavailable)
		return
	}
	body, size, err := app.services.UpdateFeed.Open(r.Context(), name)
	if err != nil {
		if errors.Is(err, domain.ErrUpdateAssetNotFound) {
			http.NotFound(w, r)
			return
		}
		app.logger.ErrorContext(r.Context(), "kobo gateway update download failed",
			"asset", name, "error", err)
		http.Error(w, "update download unavailable", http.StatusBadGateway)
		return
	}
	defer func() { _ = body.Close() }()
	w.Header().Set("Content-Type", updateAssetContentType(name))
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "private, max-age=300")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	_, _ = io.Copy(w, body)
}

func allowedUpdateAsset(name string) bool {
	switch name {
	case "kobo-gateway.dmg", "appcast.xml",
		"kobo-gateway-darwin-arm64", "kobo-gateway-darwin-arm64.sig",
		"kobo-gateway-release.txt":
		return true
	}
	if !strings.HasPrefix(name, "KoboGateway-") || !strings.HasSuffix(name, ".zip") {
		return false
	}
	build := strings.TrimSuffix(strings.TrimPrefix(name, "KoboGateway-"), ".zip")
	return build != "" && strings.Trim(build, "0123456789") == ""
}

func updateAssetContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".dmg"):
		return "application/x-apple-diskimage"
	case strings.HasSuffix(name, ".xml"):
		return "application/xml; charset=utf-8"
	case strings.HasSuffix(name, ".zip"):
		return "application/zip"
	case strings.HasSuffix(name, ".txt"):
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
