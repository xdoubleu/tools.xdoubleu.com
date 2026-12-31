package games

import (
	"context"
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	gameshttp "tools.xdoubleu.com/apps/games/api/inbound/http"
	gamesmcp "tools.xdoubleu.com/apps/games/api/inbound/mcp"
	"tools.xdoubleu.com/apps/games/api/inbound/rpc"
	gamesv1connect "tools.xdoubleu.com/gen/games/v1/gamesv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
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

// Standalone is Games in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Games }

// Routes adds the plain HTTP API, for the users of games.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	api := rest.New("Games")
	r := gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)
	gameshttp.New(s.services, s.Background, s.Logger).Owned(api.On(r.Users()))
	s.apps(api.On(r.SignedIn("an app that needs Games")))
	return api.Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Games")
	gameshttp.New(s.services, s.Background, s.Logger).Owned(api.On(r.Users()))
	return api
}

// Tools are the app's read-only tools for programs, on a server where people have
// other IDs than in Games.
type Tools struct {
	games   *Games
	account gamesmcp.Account
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Games) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// ToolsFor returns the tools; account says who a user of the server is in Games.
func (a *Games) ToolsFor(account gamesmcp.Account) Tools {
	return Tools{games: a, account: account}
}

// RegisterMCPTools adds the tools to t.
func (s Tools) RegisterMCPTools(t *mcptools.Tools) {
	gamesmcp.Register(t.Users(), s.games.services, s.account)
}

func (a *Games) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.services)
}
