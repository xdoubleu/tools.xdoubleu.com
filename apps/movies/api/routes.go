package movies

import (
	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	moviesmcp "tools.xdoubleu.com/apps/movies/api/inbound/mcp"
	"tools.xdoubleu.com/apps/movies/api/inbound/rpc"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *Movies) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		moviesv1connect.RegisterMoviesServiceHandler(
			s,
			rpc.NewHandler(a.services.Movies),
		)
	})
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Movies) RegisterMCPTools(srv *mcp.Server) {
	moviesmcp.Register(srv, a.services.Movies)
}
