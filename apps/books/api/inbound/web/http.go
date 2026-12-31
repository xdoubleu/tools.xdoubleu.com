// Package http holds the books app's plain-HTTP adapters: the Kobo sync
// protocol, the Readium web publication routes and the cover proxy. Rules live
// in services; handlers authenticate, parse and write.
package http

import (
	"log/slog"

	"tools.xdoubleu.com/apps/books/api/inbound/kobo"
	"tools.xdoubleu.com/apps/books/api/internal/services"
	"tools.xdoubleu.com/platform/api/gate"
)

// Handlers serves the books app's non-Connect HTTP routes.
type Handlers struct {
	services *services.Services
	kobo     *kobo.Protocol
	logger   *slog.Logger
}

// New returns the HTTP handlers over svc and the Kobo protocol.
func New(
	svc *services.Services,
	protocol *kobo.Protocol,
	logger *slog.Logger,
) *Handlers {
	return &Handlers{services: svc, kobo: protocol, logger: logger}
}

// Register mounts every route under /{prefix}/.
func (app *Handlers) Register(prefix string, r *gate.Router) {
	app.RegisterFiles(prefix, r)
	app.downloadRoutes(prefix, r)
	app.koboRoutes(prefix, r)
}

// Covers mounts only the covers.
func (app *Handlers) Covers(prefix string, r *gate.Router) {
	app.coverRoutes(prefix, r)
}

// RegisterFiles mounts only what pages show: covers, and the insides of books.
func (app *Handlers) RegisterFiles(prefix string, r *gate.Router) {
	app.coverRoutes(prefix, r)
	app.webPubRoutes(prefix, r)
}
