package obs

import (
	"context"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// RequireAdmin gates admin-only Connect RPCs.
func RequireAdmin(ctx context.Context) error {
	user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
	if user.Role != domain.RoleAdmin {
		return connect.NewError(
			connect.CodePermissionDenied,
			"admin access required",
		)
	}
	return nil
}

// RequireFactoryAdmin gates the connections to GitHub and Sentry, which the
// factory works with.
func RequireFactoryAdmin(ctx context.Context) error {
	user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
	if user == nil || !user.CanManage("factory") {
		return connect.NewError(
			connect.CodePermissionDenied,
			"factory admin access required",
		)
	}
	return nil
}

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
