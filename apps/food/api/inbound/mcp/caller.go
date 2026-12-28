package mcp

import (
	"context"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	shareddomain "tools.xdoubleu.com/platform/api/domain"
)

// Account returns who a user of the server with the tools is in Food.
type Account func(ctx context.Context, userID string) (string, error)

// caller returns who calls a tool, as Food knows them.
func (a Account) caller(ctx context.Context) (string, error) {
	user := contexttools.GetValue[shareddomain.User](ctx, constants.UserContextKey)
	if user == nil {
		return "", connect.Errorf(connect.CodeUnauthenticated, "user not authenticated")
	}
	return a(ctx, user.ID)
}
