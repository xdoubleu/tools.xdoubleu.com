package main

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
)

const accessSnapshotPath = "testdata/access.golden"

// TestAccessSnapshot pins who may use each address and MCP tool of each app, and
// that none was left for admins an app doesn't have. UPDATE_WIRING_SNAPSHOT=1
// rewrites the golden file.
func TestAccessSnapshot(t *testing.T) {
	mux := http.NewServeMux()
	own := gate.New(mux, testApp.logger, testApp.auth, access.Of("tools"))
	testApp.ownRoutes(own)
	routes := slices.Concat(
		own.Routes(),
		testApp.platform.Routes(mux, testApp.logger, testApp.auth),
		testApp.apps.Routes(mux, testApp.logger, testApp.auth),
	)
	slices.SortFunc(routes, func(a, b gate.Route) int {
		return strings.Compare(a.Pattern, b.Pattern)
	})
	//nolint:exhaustruct // only Name/Version identify the test server
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	for _, app := range testApp.services() {
		provider, ok := app.(MCPToolProvider)
		if !ok {
			continue
		}
		tools := mcptools.NewTools(srv, access.Of(app.GetName()))
		provider.RegisterMCPTools(tools)
		for _, tool := range tools.Added() {
			routes = append(routes, gate.Route{
				Pattern: "MCP " + tool.Name, Open: tool.Open,
			})
		}
	}
	var b strings.Builder
	b.WriteString("# address: the group that gets in, or who else does\n")
	for _, route := range routes {
		assert.NotEqual(t, "nobody", route.Open,
			"%s: open it to the app's users, or give the app admins", route.Pattern)
		fmt.Fprintf(&b, "%s: %s\n", route.Pattern, route.Open)
	}
	got := b.String()
	if os.Getenv("UPDATE_WIRING_SNAPSHOT") != "" {
		require.NoError(t, os.WriteFile(accessSnapshotPath, []byte(got), 0o600))
	}

	want, err := os.ReadFile(accessSnapshotPath)
	require.NoError(t, err)
	assert.Equal(t, string(want), got)
}
