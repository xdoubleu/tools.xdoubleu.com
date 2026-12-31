package todos

import (
	"context"
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	todoshttp "tools.xdoubleu.com/apps/todos/api/inbound/http"
	todosmcp "tools.xdoubleu.com/apps/todos/api/inbound/mcp"
	"tools.xdoubleu.com/apps/todos/api/inbound/rpc"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

func (a *Todos) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		todosv1connect.RegisterTodosServiceHandler(
			s,
			rpc.NewHandler(a.services.Todos),
		)
	})
}

// Standalone is Todos in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Todos }

// DirectPath is where the system board's hook posts. The deploy-time key in
// the address is checked by the app itself.
func (s Standalone) DirectPath() string { return "/board-hooks/" }

// Routes adds the plain HTTP API, for the users of todos.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// RoutesForApps adds what the apps that need Todos may ask on someone's behalf.
func (a *Todos) RoutesForApps(r *gate.Router) {
	api := rest.New("Todos")
	todoshttp.New(a.services.Todos, a.Logger, a.boardHookKey).ForApps(api.On(
		r.SignedIn("an app that needs Todos"),
	))
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	api := rest.New("Todos")
	on := api.On(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	))
	h := todoshttp.New(s.services.Todos, s.Logger, s.boardHookKey)
	h.Owned(on)
	h.Hooks(on)
	h.BoardHooks(on)
	h.ForApps(on)
	return api.Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Todos")
	h := todoshttp.New(s.services.Todos, s.Logger, s.boardHookKey)
	h.Owned(api.On(r.Users()))
	h.Hooks(api.On(r.SignedIn("a Pocket ID hook key")))
	h.BoardHooks(api.On(r.Public("the Todos board hook key")))
	return api
}

// Tools are the app's read and write tools, scoped to the caller, on a server that
// knows people by another id than Todos does.
type Tools struct {
	todos   *Todos
	account todosmcp.Account
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Todos) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// ToolsFor returns the tools; account says who a user of the server is in Todos.
func (a *Todos) ToolsFor(account todosmcp.Account) Tools {
	return Tools{todos: a, account: account}
}

// RegisterMCPTools adds the tools to t.
func (s Tools) RegisterMCPTools(t *mcptools.Tools) {
	todosmcp.Register(t.Users(), s.todos.services.Todos, s.account)
}
