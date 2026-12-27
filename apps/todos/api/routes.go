package todos

import (
	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	todosmcp "tools.xdoubleu.com/apps/todos/api/inbound/mcp"
	"tools.xdoubleu.com/apps/todos/api/inbound/rpc"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *Todos) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		todosv1connect.RegisterTodosServiceHandler(
			s,
			rpc.NewHandler(a.services.Todos),
		)
	})
}

// RegisterMCPTools exposes the app's read and write tools, scoped to the caller.
func (a *Todos) RegisterMCPTools(srv *mcp.Server) {
	todosmcp.Register(srv, a.services.Todos)
}
