package games

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	gamesmcp "tools.xdoubleu.com/apps/games/api/inbound/mcp"
	"tools.xdoubleu.com/apps/games/api/inbound/rpc"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	iapp "tools.xdoubleu.com/platform/api/app"
)

func (a *Games) Routes(prefix string, mux *http.ServeMux) {
	mux.HandleFunc(
		"GET /"+prefix+"/api/progress",
		a.services.Auth.AppAccess(prefix, a.services.WebSocket.Handler()),
	)
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			gamesv1connect.RegisterGamesServiceHandler(
				s,
				a.connectHandler(),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools, scoped to
// the caller.
func (a *Games) RegisterMCPTools(srv *mcp.Server) {
	gamesmcp.Register(srv, a.services)
}

func (a *Games) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.services)
}
