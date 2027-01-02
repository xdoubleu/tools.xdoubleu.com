package games_test

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/jobqueue"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/logging"
	"tools.xdoubleu.com/common/api/mcptools"
)

// Games' own program has no sign-in service: its jobs start without one.
func TestStandaloneStartsItsJobs(t *testing.T) {
	app := games.Standalone{
		Games: games.New(t.Context(), nil, logging.NewNopLogger(), testCfg, testDB),
	}

	require.NoError(t, jobqueue.CreateTable(t.Context(), testDB))
	require.NoError(t, app.Start())
	require.Error(t, app.Start(), "the jobs were there already")
}

// On the old server someone has another ID than in Games.
func TestToolsReadWhatThePersonHasInGames(t *testing.T) {
	const oldID = "tools-old-id"
	//nolint:exhaustruct // a name is enough
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	testApp.ToolsFor(func(_ context.Context, user string) (string, error) {
		assert.Equal(t, oldID, user)
		return "tools-games-id", nil
	}).RegisterMCPTools(mcptools.NewTools(srv, access.Of("games")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			//nolint:exhaustruct // only who it is and what they may use matter
			user := shareddomain.User{
				ID: oldID, Role: shareddomain.RoleUser,
				AppAccess: []string{"games"}, Groups: []string{"games"},
			}
			return next(context.WithValue(ctx, constants.UserContextKey, user), method, req)
		}
	})
	toServer, toClient := mcp.NewInMemoryTransports()
	server, err := srv.Connect(t.Context(), toServer, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = server.Close() })
	//nolint:exhaustruct // a name is enough
	session, err := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil).
		Connect(t.Context(), toClient, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	//nolint:exhaustruct // it takes no arguments
	res, err := session.CallTool(t.Context(),
		&mcp.CallToolParams{Name: "games_get_integrations"})

	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Len(t, res.Content, 1)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	assert.Contains(t, text.Text, "76561197960287930")
}
