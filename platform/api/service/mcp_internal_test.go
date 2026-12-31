package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/kit/api/logging"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/mcptools"
)

type mcpApp struct{ testApp }

func (mcpApp) RegisterMCPTools(add *mcptools.Tools) {
	read := func(ctx context.Context, _ mcptools.NoArgs) (proto.Message, error) {
		user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
		channel := contexttools.GetValue[string](
			ctx, constants.AuthChannelContextKey,
		)
		if user == nil {
			return nil, context.Canceled
		}
		gotChannel := ""
		if channel != nil {
			gotChannel = *channel
		}
		return wrapperspb.String(strings.Join([]string{
			user.ID, user.PrincipalID, string(user.Role), gotChannel,
			strings.Join(user.AppAccess, ","), strings.Join(user.WriteAccess, ","),
		}, "|")), nil
	}
	write := func(context.Context, mcptools.NoArgs) (proto.Message, error) {
		return wrapperspb.String("written"), nil
	}
	mcptools.AddReadTool(add.Users(), "food_see", "see", read)
	mcptools.AddWriteTool(add.Users(), "food_change", "change", write)
}

// sending adds what the gateway sends about a program.
type sending http.Header

func (s sending) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, values := range s {
		r.Header[name] = values
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (s *serviceMCP) connect(t *testing.T, header http.Header) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(
		//nolint:exhaustruct // only Name/Version identify the test client
		&mcp.Implementation{Name: "test", Version: "0"}, nil,
	)
	//nolint:exhaustruct // only endpoint and headers matter
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   s.server.URL + "/mcp",
		HTTPClient: &http.Client{Transport: sending(header)},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

type serviceMCP struct {
	server  *httptest.Server
	handler http.Handler
	pages   func() *http.Request
}

func startServiceMCP(t *testing.T) *serviceMCP {
	t.Helper()
	pages, last := pagesServer(t)
	app := mcpApp{testApp{}}
	api, err := apiHandler(
		"food", app, testKey, nil, logging.NewNopLogger(),
	)
	require.NoError(t, err)
	handler := front(
		testKey, pages, directly(app, api), logging.NewNopLogger(),
	)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return &serviceMCP{server: server, handler: handler, pages: last}
}

func gatewayHeader(key, groups, scopes string) http.Header {
	return http.Header{
		"X-Gateway-Key": {key},
		"X-User-Id":     {"subject-1"},
		"X-User-Groups": {groups},
		"X-User-Scopes": {scopes},
	}
}

func TestStandaloneMCPIsOnlyThroughTheGatewayAndItsKey(t *testing.T) {
	s := startServiceMCP(t)
	post := func(header http.Header) int {
		req, err := http.NewRequestWithContext(
			t.Context(), http.MethodPost, s.server.URL+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`),
		)
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		for name, values := range header {
			req.Header[name] = values
		}
		res, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer res.Body.Close()
		return res.StatusCode
	}
	for _, header := range []http.Header{
		nil,
		gatewayHeader("", "food", "food:read"),
		gatewayHeader("another-app", "food", "food:read"),
	} {
		assert.Equal(t, http.StatusForbidden, post(header), header)
	}
	assert.Nil(t, s.pages())

	// The same key without a user is still refused by the MCP handler.
	header := gatewayHeader(testKey, "food", "food:read")
	header.Del("X-User-Id")
	assert.Equal(t, http.StatusForbidden, post(header))

	// Other paths still go to the pages.
	res := send(
		s.handler, http.MethodGet, "/", KeyHeader, testKey,
		userHeader, "u1", groupsHeader, "food",
	)
	assert.Equal(t, http.StatusOK, res.StatusCode)
	require.NotNil(t, s.pages())
}

func TestStandaloneMCPActAsTheProgramsPersonWithScopedRights(t *testing.T) {
	s := startServiceMCP(t)
	session := s.connect(t, gatewayHeader(
		testKey, "food", "openid food:read",
	))
	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	names := []string{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	assert.ElementsMatch(t, []string{"food_see", "food_change"}, names)

	//nolint:exhaustruct // name and arguments are all a call needs
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "food_see",
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	texts := []string{}
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			texts = append(texts, text.Text)
		}
	}
	require.NotEmpty(t, texts)
	assert.Contains(t, texts[0], "subject-1|subject-1|agent|mcp|food|")

	// Read only: changing is refused.
	//nolint:exhaustruct // name and arguments are all a call needs
	res, err = session.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "food_change",
	})
	require.NoError(t, err)
	assert.True(t, res.IsError)

	// The token also allowed changing, but not another app.
	writeSession := s.connect(t, gatewayHeader(
		testKey, "food", "food:read food:write",
	))
	//nolint:exhaustruct // name and arguments are all a call needs
	res, err = writeSession.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "food_change",
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)

	// Someone outside the app's group sees and calls nothing.
	other := s.connect(t, gatewayHeader(
		testKey, "books", "food:read food:write",
	))
	tools, err = other.ListTools(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, tools.Tools)
	//nolint:exhaustruct // name and arguments are all a call needs
	res, err = other.CallTool(t.Context(), &mcp.CallToolParams{
		Name: "food_see",
	})
	if err == nil {
		assert.True(t, res.IsError)
	}
}
