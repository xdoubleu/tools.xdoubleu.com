package learningpaths

import (
	"context"
	"fmt"

	connectv2 "connectrpc.com/connect/v2"

	lpmcp "tools.xdoubleu.com/apps/learningpaths/api/inbound/mcp"
	"tools.xdoubleu.com/apps/learningpaths/api/inbound/rpc"
	"tools.xdoubleu.com/gen/learningpaths/v1/learningpathsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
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

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *LearningPaths) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// Tools are Learning paths' tools for Claude and other programs.
type Tools struct {
	app     *LearningPaths
	account lpmcp.Account
}

// ToolsFor returns the tools; account says who a user of the server is in
// Learning paths.
func (a *LearningPaths) ToolsFor(account lpmcp.Account) Tools {
	return Tools{app: a, account: account}
}

// RegisterMCPTools adds the tools.
func (t Tools) RegisterMCPTools(add *mcptools.Tools) {
	lpmcp.Register(add.Users(), t.app.services.LearningPaths,
		t.app.services.Todoist, t.account)
}
