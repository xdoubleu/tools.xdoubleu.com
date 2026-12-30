package taste

import (
	"context"
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	tastehttp "tools.xdoubleu.com/apps/taste/api/inbound/http"
	tastemcp "tools.xdoubleu.com/apps/taste/api/inbound/mcp"
	"tools.xdoubleu.com/apps/taste/api/inbound/rpc"
	"tools.xdoubleu.com/gen/taste/v1/tastev1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

func (a *Taste) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		tastev1connect.RegisterTasteServiceHandler(
			s,
			a.handler(),
		)
	})
}

// Standalone is Taste in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Taste }

// Start adds no jobs: they go over everyone who uses Taste, which only the old
// server knows.
func (Standalone) Start() error { return nil }

// Routes adds the plain HTTP API, for the users of taste.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Taste")
	tastehttp.New(s.services, s.jobQueue, s.Logger).Owned(api.On(r.Users()))
	return api
}

func (a *Taste) handler() *rpc.Handler {
	return rpc.NewHandler(a.services, a.jobQueue)
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Taste) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// Tools are Taste's tools for Claude and other programs.
type Tools struct {
	app     *Taste
	account tastemcp.Account
}

// ToolsFor returns the tools; account says who a user of the server is in Taste.
func (a *Taste) ToolsFor(account tastemcp.Account) Tools {
	return Tools{app: a, account: account}
}

// RegisterMCPTools adds the tools.
func (t Tools) RegisterMCPTools(add *mcptools.Tools) {
	tastemcp.Register(add.Users(), t.app.services, t.account)
}
