package learningpaths

import (
	"fmt"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	lpmcp "tools.xdoubleu.com/apps/learningpaths/api/inbound/mcp"
	"tools.xdoubleu.com/apps/learningpaths/api/inbound/rpc"
	"tools.xdoubleu.com/gen/learningpaths/v1/learningpathsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *LearningPaths) Routes(prefix string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		learningpathsv1connect.RegisterLearningPathsServiceHandler(
			s,
			rpc.NewHandler(a.services.LearningPaths),
		)
		learningpathsv1connect.RegisterTodoistServiceHandler(
			s,
			rpc.NewTodoistHandler(a.services.Todoist),
		)
	})

	// The Todoist OAuth callback is a plain HTTP redirect, not ConnectRPC.
	r.Users().HandleFunc(
		fmt.Sprintf("GET /%s/oauth/todoist/callback", prefix),
		a.todoistOAuthCallbackRoute(),
	)
}

// RegisterMCPTools exposes four read and three write tools on the combined
// apps MCP server.
func (a *LearningPaths) RegisterMCPTools(srv *mcp.Server) {
	lpmcp.Register(srv, a.services.LearningPaths, a.services.Todoist)
}
