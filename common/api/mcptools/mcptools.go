// Package mcptools holds shared MCP building blocks: the gate in front of every
// app's tools and the JSON result marshaler.
package mcptools

import (
	"context"
	"encoding/json"

	"connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"tools.xdoubleu.com/common/api/domain"
	"tools.xdoubleu.com/common/api/kit/constants"
	"tools.xdoubleu.com/common/api/kit/contexttools"
)

// NoArgs is the empty tool input; a struct so its schema is an object, as MCP
// requires.
type NoArgs struct{}

// RequireAppAccess asks the shared access model whether the caller may read
// appName. Read handlers scope queries to the user, so a tool grants exactly
// the caller's HTTP access.
func RequireAppAccess(ctx context.Context, appName string) error {
	user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
	if user != nil && user.CanAccess(appName) {
		return nil
	}
	return connect.NewError(
		connect.CodePermissionDenied,
		"access to "+appName+" required",
	)
}

// RequireAppWrite is RequireAppAccess for mutating tools: an agent needs the
// write level, since it can hold an app read-only. A person's access
// is always both.
func RequireAppWrite(ctx context.Context, appName string) error {
	user := contexttools.GetValue[domain.User](ctx, constants.UserContextKey)
	if user != nil && user.CanWrite(appName) {
		return nil
	}
	return connect.NewError(
		connect.CodePermissionDenied,
		"write access to "+appName+" required",
	)
}

// Result marshals a JSON-serializable value to a tool result, as JSON text
// content and as structured output (raw JSON, embedded by the SDK).
func Result(v any) (*mcp.CallToolResult, any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, nil, err
	}
	//nolint:exhaustruct // only Content carries the tool output
	return &mcp.CallToolResult{
		//nolint:exhaustruct // TextContent needs only Text
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}},
	}, json.RawMessage(data), nil
}
