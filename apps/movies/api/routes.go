package movies

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	movieshttp "tools.xdoubleu.com/apps/movies/api/inbound/http"
	moviesmcp "tools.xdoubleu.com/apps/movies/api/inbound/mcp"
	"tools.xdoubleu.com/apps/movies/api/inbound/rpc"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

func (a *Movies) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		moviesv1connect.RegisterMoviesServiceHandler(
			s,
			rpc.NewHandler(a.services.Movies),
		)
	})
}

// Standalone is Movies in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Movies }

// Routes adds the plain HTTP API, for the users of movies.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Movies")
	movieshttp.New(s.services.Movies, s.Logger).Owned(api.On(r.Users()))
	return api
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Movies) RegisterMCPTools(t *mcptools.Tools) {
	moviesmcp.Register(t.Users(), a.services.Movies)
}
