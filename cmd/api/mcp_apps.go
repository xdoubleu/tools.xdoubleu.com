package main

import (
	"net/http"
	"net/url"

	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/platform/api/identity/oauth2as"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/obs"
)

// The apps MCP server exposes each app's read RPCs plus admin observability
// tools over streamable HTTP. Tools are gated by per-app access or
// obs.requireObservability. The observability tools live in platform/api/obs.
// Deliberate mutations are opt-in per app behind a write grant.
// Vendor wrappers are retired in favour of wardcase.

const (
	appsMCPServerName = "tools-apps"

	appsMCPPath = "/apps/mcp"
	// appsResourceMetadataPath is the resource-scoped RFC 9728 metadata document.
	appsResourceMetadataPath = "/.well-known/oauth-protected-resource/apps/mcp"
)

func (app *Application) appsResourceMetadataURL() string {
	return app.config.APIURL + appsResourceMetadataPath
}

// appsMCPRoute is the gated apps MCP endpoint.
func (app *Application) appsMCPRoute() http.Handler {
	return app.mcpResource().BearerRoute(
		app.appsResourceMetadataURL(), app.appsMCPHandler(),
	)
}

func (app *Application) appsMCPHandler() http.Handler {
	return platformmcp.StreamableHandler(app.logger, app.newAppsMCPServer())
}

// newAppsMCPServer builds the MCP server from every MCPToolProvider plus the
// observability tools.
func (app *Application) newAppsMCPServer() *mcp.Server {
	srv := platformmcp.NewServer(app.logger, appsMCPServerName)
	for _, a := range app.services() {
		if provider, ok := a.(MCPToolProvider); ok {
			provider.RegisterMCPTools(srv)
		}
	}
	obs.RegisterMCPTools(srv, app.obsDeps())

	return srv
}

// programRoutes serves the same tools on their own host, for programs that act for a
// person with a token from Pocket ID. Nothing else of the api is reachable there.
func (app *Application) programRoutes(mux *http.ServeMux) {
	address, err := url.Parse(app.config.MCPURL)
	if app.config.MCPURL == "" || app.config.PocketIDIssuer == "" ||
		err != nil || address.Hostname() == "" {
		return
	}
	programs := pocketid.NewPrograms(
		pocketidadapters.NewProgramTokens(app.pocketIDProvider(), app.config.MCPURL),
		pocketidadapters.NewLinks(app.db), app.auth, app.appNames, app.logger,
	)
	resource := platformmcp.Resource{
		Tokens: programs,
		APIURL: app.config.MCPURL,
		Issuer: app.config.PocketIDIssuer,
		Scopes: programs.Scopes(),
	}
	mux.Handle(address.Hostname()+platformmcp.RootResourceMetadataPath,
		mcpauth.ProtectedResourceMetadataHandler(
			resource.ResourceMetadataFor("", "xdoubleu apps"),
		))
	mux.Handle(address.Hostname()+"/{$}", resource.BearerRoute(
		app.config.MCPURL+platformmcp.RootResourceMetadataPath, app.appsMCPHandler(),
	))
	mux.Handle(address.Hostname()+"/", http.NotFoundHandler())
}

// mcpResource is the MCP resource server for the embedded authorization server.
func (app *Application) mcpResource() platformmcp.Resource {
	return platformmcp.Resource{
		Tokens: app.jobTokens.or(app.auth),
		APIURL: app.config.APIURL,
		Issuer: app.config.AuthIssuer,
		// Advertising offline_access makes clients request a refresh token.
		Scopes: []string{oauth2as.OfflineAccessScope},
	}
}
