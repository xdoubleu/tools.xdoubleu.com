package mcptools_test

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

func empty(context.Context, mcptools.NoArgs) (proto.Message, error) {
	return &emptypb.Empty{}, nil
}

// booksTools serves one tool of each kind and returns who may use them.
func booksTools(
	t *testing.T, user *domain.User, groups access.Groups,
) (*mcp.ClientSession, []mcptools.Tool) {
	t.Helper()
	ctx := context.Background()
	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	tools := mcptools.NewTools(srv, groups)
	mcptools.AddReadTool(tools, "forgotten", "forgotten", empty)
	mcptools.AddReadTool(tools.Users(), "read", "read", empty)
	mcptools.AddWriteTool(tools.Users(), "write", "write", empty)
	//nolint:exhaustruct // name and URI are all a resource needs
	tools.Users().AddResource(
		&mcp.Resource{Name: "guide", URI: "books://guide"}, echoResource,
	)
	srv.AddReceivingMiddleware(withUser(user))

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })
	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session, tools.Added()
}

func usable(t *testing.T, session *mcp.ClientSession) []string {
	t.Helper()
	names := []string{}
	for _, name := range []string{"forgotten", "read", "write"} {
		res, err := session.CallTool(t.Context(), callParams(name))
		require.NoError(t, err)
		if !res.IsError {
			names = append(names, name)
		}
	}
	//nolint:exhaustruct // the URI is all a read needs
	_, err := session.ReadResource(
		t.Context(), &mcp.ReadResourceParams{URI: "books://guide"},
	)
	if err == nil {
		names = append(names, "guide")
	}
	return names
}

func TestWhoMayUseATool(t *testing.T) {
	with := func(role domain.Role, apps, write []string) *domain.User {
		u := user(role)
		u.AppAccess, u.WriteAccess = apps, write
		return u
	}
	books := []string{"books"}
	for name, tt := range map[string]struct {
		user *domain.User
		want []string
	}{
		"nobody": {nil, []string{}},
		"admin": {
			user(domain.RoleAdmin), []string{"forgotten", "read", "write", "guide"},
		},
		"user of the app": {
			with(domain.RoleUser, books, nil), []string{"read", "write", "guide"},
		},
		"user of another": {with(domain.RoleUser, []string{"food"}, nil), []string{}},
		"agent that reads": {
			with(domain.RoleAgent, books, nil), []string{"read", "guide"},
		},
		"agent that writes": {
			with(domain.RoleAgent, books, books), []string{"read", "write", "guide"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			session, _ := booksTools(t, tt.user, access.Of("books"))
			assert.Equal(t, tt.want, usable(t, session))
		})
	}
}

func TestToolsOfAnAppWithoutGroupsAreClosed(t *testing.T) {
	session, added := booksTools(
		t, user(domain.RoleAdmin), access.Of("not in apps.json"),
	)

	assert.Empty(t, usable(t, session))
	for _, tool := range added {
		assert.Equal(t, "nobody", tool.Open, tool.Name)
	}
}
