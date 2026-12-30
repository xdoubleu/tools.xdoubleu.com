package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
	"tools.xdoubleu.com/platform/api/mcptools"
)

// TestProgramsCanAskForWhatExists: mcp.json offers reading and changing an app exactly
// when the app has tools for it. Not the factory, which is left out on purpose.
func TestProgramsCanAskForWhatExists(t *testing.T) {
	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	want := map[string][]string{}
	for _, app := range testApp.services() {
		provider, ok := app.(MCPToolProvider)
		if !ok || app.GetName() == "factory" {
			continue
		}
		tools := mcptools.NewTools(srv, access.Of(app.GetName()))
		provider.RegisterMCPTools(tools)
		rights := map[string]bool{}
		for _, tool := range tools.Added() {
			rights["read"] = true
			if tool.Write {
				rights["write"] = true
			}
		}
		want[app.GetName()] = slices.Sorted(maps.Keys(rights))
	}
	assert.Equal(t, want, access.Programs())
}

// gatewaySays sends what the gateway says about a program and its person.
type gatewaySays map[string]string

func (g gatewaySays) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, value := range g {
		r.Header.Set(name, value)
	}
	return http.DefaultTransport.RoundTrip(r)
}

// gatewayAddress is where the gateway brings programs, after the server's name.
func gatewayAddress(t *testing.T) string {
	t.Helper()
	settings, err := os.ReadFile("../../infra/services/gateway/config.yaml")
	require.NoError(t, err)
	found := regexp.MustCompile(`http://\$\{MCP_ADDRESS\}([^"]+)`).
		FindSubmatch(settings)
	require.NotNil(t, found)
	return string(found[1])
}

// wholeServer is the server as it runs live: with the pages in front of the API.
func wholeServer(t *testing.T) *httptest.Server {
	t.Helper()
	handler, err := testApp.Handler()
	require.NoError(t, err)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func TestMCPThroughTheGateway(t *testing.T) {
	address := gatewayAddress(t)
	key := strings.Repeat("k", 32)
	before := testApp.config
	testApp.config.MCPGatewayKey = key
	testApp.config.WebDir = buildDir(t)
	t.Cleanup(func() { testApp.config = before })
	server := wholeServer(t)

	user, err := testApp.auth.ResolveToken(t.Context(), freshTestUser(t))
	require.NoError(t, err)
	subject := uuid.NewString()
	require.NoError(t, pocketidadapters.NewLinks(testApp.db).Link(t.Context(), user.ID,
		pocketid.Identity{Subject: subject, Username: "someone"}))

	status := func(says gatewaySays) int {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodPost,
			server.URL+address, strings.NewReader("{}"))
		require.NoError(t, reqErr)
		res, resErr := says.RoundTrip(req)
		require.NoError(t, resErr)
		defer res.Body.Close()
		return res.StatusCode
	}
	assert.Equal(t, http.StatusForbidden, status(gatewaySays{"X-User-Id": subject}))
	assert.Equal(t, http.StatusForbidden, status(gatewaySays{
		"X-Gateway-Key": key, "X-User-Id": uuid.NewString(),
	}))
	assert.Equal(t, http.StatusForbidden, status(gatewaySays{"X-Gateway-Key": key}))

	//nolint:exhaustruct // the defaults are fine
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	//nolint:exhaustruct // the defaults are fine
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: server.URL + address,
		HTTPClient: &http.Client{Transport: gatewaySays{
			"X-Gateway-Key": key, "X-User-Id": subject,
			"X-User-Groups": "todos,factory", "X-User-Scopes": "openid todos:read",
		}},
	}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.NotEmpty(t, tools.Tools)
	for _, tool := range tools.Tools {
		assert.True(t, strings.HasPrefix(tool.Name, "todos_"), tool.Name)
	}
	call := func(name string, args map[string]any) bool {
		//nolint:exhaustruct // the defaults are fine
		res, callErr := session.CallTool(t.Context(), &mcp.CallToolParams{
			Name: name, Arguments: args,
		})
		return callErr == nil && !res.IsError
	}
	assert.True(t, call("todos_list_projects", nil))
	assert.False(t, call("todos_add_task", map[string]any{"text": "Buy milk"}))
	assert.False(t, call("factory_list_tasks", nil))

	// Without a key in the settings nobody gets in, whatever they send.
	testApp.config.MCPGatewayKey = ""
	server = wholeServer(t)
	assert.Equal(t, http.StatusForbidden, status(gatewaySays{
		"X-Gateway-Key": "", "X-User-Id": subject,
	}))
}
