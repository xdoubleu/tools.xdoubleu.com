package shoppinglist

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	shoppingmcp "tools.xdoubleu.com/apps/shoppinglist/api/inbound/mcp"
	"tools.xdoubleu.com/apps/shoppinglist/api/inbound/rpc"
	"tools.xdoubleu.com/gen/shoppinglist/v1/shoppinglistv1connect"
	iapp "tools.xdoubleu.com/platform/api/app"
)

func (a *ShoppingList) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			shoppinglistv1connect.RegisterShoppingListServiceHandler(
				s,
				rpc.NewHandler(a.services.Shopping),
			)
		},
	)
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools.
func (a *ShoppingList) RegisterMCPTools(srv *mcp.Server) {
	shoppingmcp.Register(srv, a.services.Shopping)
}
