package obs

import (
	"context"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/platform/api/mcptools"
)

// RequireObservability gates the observability MCP tools: admins, the service
// role (no access to user data) and agents granted the tool.
func RequireObservability(ctx context.Context, tool string) error {
	if !mcptools.CanObserve(ctx, tool) {
		return connect.NewError(
			connect.CodePermissionDenied,
			"admin access required",
		)
	}
	return nil
}
