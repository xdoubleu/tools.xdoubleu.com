package todos

import (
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

// Routes serves the plain HTTP API, and the RPCs for the pages in the browser app.
func (a *Todos) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		todosv1connect.RegisterTodosServiceHandler(
			s,
			rpc.NewHandler(a.services.Todos),
		)
	})
	a.api(r)
}

// Describe returns the OpenAPI description of the plain HTTP routes.
func (a *Todos) Describe() ([]byte, error) {
	return a.api(gate.New(
		http.NewServeMux(), a.Logger, a.SignIn(), access.Of(a.GetName()),
	)).Describe()
}

// api adds the plain HTTP routes to r and returns their description.
func (a *Todos) api(r *gate.Router) *rest.API {
	api := rest.New("Todos")
	todoshttp.New(a.services.Todos, a.Logger).Owned(api.On(r.Users()))
	return api
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Todos) RegisterMCPTools(t *mcptools.Tools) {
	todosmcp.Register(t.Users(), a.services.Todos)
}
