// Package rest serves an app's plain HTTP API from typed handlers, and describes
// it as OpenAPI.
package rest

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"tools.xdoubleu.com/platform/api/gate"
)

// API collects the routes of one app into one description.
type API struct{ config huma.Config }

// New starts the API of the app called title.
func New(title string) *API {
	config := huma.DefaultConfig(title, "1")
	// The description is a file in the repo, not an address on the server.
	config.OpenAPIPath, config.DocsPath, config.SchemasPath = "", "", ""
	config.CreateHooks = nil
	return &API{config: config}
}

// On adds routes through router, which decides who may use them.
func (a *API) On(router *gate.Router) huma.API {
	return humago.New(gated{router}, a.config)
}

// Describe returns the OpenAPI description of every route added so far.
func (a *API) Describe() ([]byte, error) { return a.config.YAML() }

type gated struct{ router *gate.Router }

func (g gated) HandleFunc(
	pattern string, handler func(http.ResponseWriter, *http.Request),
) {
	g.router.HandleFunc(pattern, handler)
}

// ServeHTTP is only there for the interface: the server's own mux serves.
func (g gated) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	http.NotFound(w, r)
}
