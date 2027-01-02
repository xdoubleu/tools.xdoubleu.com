package todos_test

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	todostest "tools.xdoubleu.com/apps/todos/api/internal/todostest"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

func TestRegisterMCPToolsUsesPocketIDIDs(t *testing.T) {
	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	testApp.RegisterMCPTools(mcptools.NewTools(srv, access.Of("todos")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(
			ctx context.Context, method string, req mcp.Request,
		) (mcp.Result, error) {
			//nolint:exhaustruct // only the ID and app grant matter here
			user := shareddomain.User{
				ID: todostest.UserID, Role: shareddomain.RoleAgent,
				AppAccess: []string{"todos"},
				Groups:    nil,
			}
			return next(
				context.WithValue(ctx, constants.UserContextKey, user),
				method, req,
			)
		}
	})
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(
		&mcp.Implementation{Name: "client", Version: "0"}, nil,
	)
	session, err := client.Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	//nolint:exhaustruct // name and arguments are all a call needs
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "todos_list_projects",
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)
}
