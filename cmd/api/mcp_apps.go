package main

import (
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/platform/api/access"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/mcptools"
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
			provider.RegisterMCPTools(mcptools.NewTools(srv, access.Of(a.GetName())))
		}
	}
	obs.RegisterMCPTools(srv, app.obsDeps())

	return srv
}

// mcpResource is the MCP resource server for the embedded authorization server.
func (app *Application) mcpResource() platformmcp.Resource {
	return platformmcp.Resource{
		Tokens: app.auth,
		APIURL: app.config.APIURL,
		Issuer: app.config.AuthIssuer,
	}
}
