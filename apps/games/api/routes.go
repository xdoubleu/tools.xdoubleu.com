package games

import (
	connectv2 "connectrpc.com/connect/v2"

	gamesmcp "tools.xdoubleu.com/apps/games/api/inbound/mcp"
	"tools.xdoubleu.com/apps/games/api/inbound/rpc"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
)

func (a *Games) Routes(prefix string, r *gate.Router) {
	r.Users().HandleFunc(
		"GET /"+prefix+"/api/progress", a.services.WebSocket.Handler(),
	)
	r.Users().Connect(func(s *connectv2.Server) {
		gamesv1connect.RegisterGamesServiceHandler(
			s,
			a.connectHandler(),
		)
	})
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools, scoped to
// the caller.
func (a *Games) RegisterMCPTools(t *mcptools.Tools) {
	gamesmcp.Register(t.Users(), a.services)
}

func (a *Games) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.services)
}
