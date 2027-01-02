package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/feeds/api/internal/feedstest"
	"tools.xdoubleu.com/common/api/access"
	shareddomain "tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/mcptools"
)

func newMCPSession(t *testing.T, user *shareddomain.User) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()

	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	feedstest.App.RegisterMCPTools(mcptools.NewTools(srv, access.Of("feeds")))
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(
			ctx context.Context, method string, req mcp.Request,
		) (mcp.Result, error) {
			if user != nil {
				ctx = context.WithValue(ctx, constants.UserContextKey, *user)
			}
			return next(ctx, method, req)
		}
	})

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := srv.Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	//nolint:exhaustruct // only Name/Version identify the test client
	client := mcp.NewClient(&mcp.Implementation{Name: "client", Version: "0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func callFeedsTool(
	t *testing.T, session *mcp.ClientSession, name string, args map[string]any,
) *mcp.CallToolResult {
	t.Helper()
	res, err := session.CallTool(
		t.Context(),
		//nolint:exhaustruct // name and arguments are all a call needs
		&mcp.CallToolParams{Name: name, Arguments: args},
	)
	require.NoError(t, err, name)
	return res
}

// mcpAdmin passes the tools' app-access gate.
func mcpAdmin() *shareddomain.User {
	//nolint:exhaustruct // ID and role are all the gate and tools read
	return &shareddomain.User{ID: feedstest.UserID, Role: shareddomain.RoleAdmin}
}

// TestMCPTools_ReadTools exercises every feeds tool against a real app.
func TestMCPTools_ReadTools(t *testing.T) {
	session := newMCPSession(t, mcpAdmin())

	for _, tc := range []struct {
		name  string
		args  map[string]any
		array string
	}{
		{"feeds_list_feeds", nil, "feeds"},
		{"feeds_list_items", nil, "items"},
		// A feed_id matching nothing still succeeds, proving the arg is
		// forwarded.
		{"feeds_list_items", map[string]any{
			"feed_id": "00000000-0000-0000-0000-000000000000",
		}, "items"},
		{"feeds_list_items", map[string]any{"filtered_only": true}, "items"},
		{"feeds_list_items", map[string]any{"view": "expired"}, "items"},
		{"feeds_list_items", map[string]any{"view": "saved"}, "items"},
		{"feeds_list_filter_rules", nil, "rules"},
		{"feeds_get_filter_rule_suggestions", nil, "suggestions"},
		{"feeds_list_curated", nil, "items"},
		{"feeds_get_drop_suggestions", nil, "suggestions"},
	} {
		res := callFeedsTool(t, session, tc.name, tc.args)
		assert.False(t, res.IsError, tc.name)
		require.NotEmpty(t, res.Content)
		text, ok := res.Content[0].(*mcp.TextContent)
		require.True(t, ok, tc.name)
		var decoded map[string]json.RawMessage
		require.NoError(t, json.Unmarshal([]byte(text.Text), &decoded), tc.name)
		assert.NotEqual(t, "null", string(decoded[tc.array]), tc.name)
	}
}

// TestMCPTools_ReadToolsIncludeSeeded exercises each list mapping with data.
func TestMCPTools_ReadToolsIncludeSeeded(t *testing.T) {
	session := newMCPSession(t, mcpAdmin())
	feedID, _ := feedstest.CreateEmailFeedFor(t)
	itemID := feedstest.SeedAgedItem(t, feedID, "seed-coverage", 0, "")
	feedstest.SeedAgedItem(t, feedID, "seed-expired", 0, "expired_at = now()")
	_, err := feedstest.App.Services.Feeds.CreateFilterRule(
		context.Background(), feedstest.UserID, nil, "title", "zzz",
	)
	require.NoError(t, err)

	for _, tc := range []struct {
		name  string
		args  map[string]any
		value string
	}{
		{"feeds_list_feeds", nil, feedID},
		{"feeds_list_items", nil, "seed-coverage"},
		{"feeds_list_items", map[string]any{"view": "expired"}, "seed-expired"},
		{"feeds_get_item", map[string]any{"item_id": itemID}, "seed-coverage"},
		{"feeds_list_filter_rules", nil, "zzz"},
	} {
		res := callFeedsTool(t, session, tc.name, tc.args)
		assert.False(t, res.IsError, tc.name)
		require.NotEmpty(t, res.Content)
		text, ok := res.Content[0].(*mcp.TextContent)
		require.True(t, ok, tc.name)
		assert.Contains(t, text.Text, tc.value, tc.name)
	}
}

func TestMCPTools_GetItemUnknownIsAnError(t *testing.T) {
	session := newMCPSession(t, mcpAdmin())

	res := callFeedsTool(t, session, "feeds_get_item", map[string]any{
		"item_id": "00000000-0000-0000-0000-000000000000",
	})
	assert.True(t, res.IsError)
}

func TestMCPTools_NeedAppAccess(t *testing.T) {
	session := newMCPSession(t, nil)

	res := callFeedsTool(t, session, "feeds_list_feeds", nil)
	assert.True(t, res.IsError)
}
