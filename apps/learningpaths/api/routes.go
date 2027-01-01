package learningpaths

import (
	"context"

	lpmcp "tools.xdoubleu.com/apps/learningpaths/api/inbound/mcp"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// Routes adds nothing: the plain HTTP API lives on Standalone.
func (*LearningPaths) Routes(_ string, _ *gate.Router) {}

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
	lpmcp.Register(add.Users(), t.app.services.LearningPaths, t.account)
}
