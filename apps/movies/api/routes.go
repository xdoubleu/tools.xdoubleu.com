package movies

import (
	"context"
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	movieshttp "tools.xdoubleu.com/apps/movies/api/inbound/http"
	moviesmcp "tools.xdoubleu.com/apps/movies/api/inbound/mcp"
	"tools.xdoubleu.com/apps/movies/api/inbound/rpc"
	"tools.xdoubleu.com/gen/movies/v1/moviesv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/family"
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

// ApplyMigrations also makes the family tables that the shared list's lookup
// reads.
func (s Standalone) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	if err := family.CreateTables(ctx, db); err != nil {
		return err
	}
	return s.Movies.ApplyMigrations(ctx, db)
}

// Routes adds the plain HTTP API, for the users of movies.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	api := rest.New("Movies")
	r := gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)
	movieshttp.New(s.services.Movies, s.Logger).Owned(api.On(r.Users()))
	s.apps(api.On(r.SignedIn("an app that needs Movies")))
	return api.Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Movies")
	movieshttp.New(s.services.Movies, s.Logger).Owned(api.On(r.Users()))
	return api
}

// Tools are the app's tools for programs, on a server where people have other IDs
// than in Movies.
type Tools struct {
	movies  *Movies
	account moviesmcp.Account
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Movies) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// ToolsFor returns the tools; account says who a user of the server is in Movies.
func (a *Movies) ToolsFor(account moviesmcp.Account) Tools {
	return Tools{movies: a, account: account}
}

// RegisterMCPTools adds the tools to t.
func (s Tools) RegisterMCPTools(t *mcptools.Tools) {
	moviesmcp.Register(t.Users(), s.movies.services.Movies, s.account)
}
