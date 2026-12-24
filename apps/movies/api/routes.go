package movies

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	moviesmcp "tools.xdoubleu.com/apps/movies/api/inbound/mcp"
	"tools.xdoubleu.com/apps/movies/api/inbound/rpc"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	iapp "tools.xdoubleu.com/platform/api/app"
)

func (a *Movies) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			moviesv1connect.RegisterMoviesServiceHandler(
				s,
				rpc.NewHandler(a.services.Movies),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Movies) RegisterMCPTools(srv *mcp.Server) {
	moviesmcp.Register(srv, a.services.Movies)
}
