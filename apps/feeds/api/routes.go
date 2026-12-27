package feeds

import (
	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	feedsmcp "tools.xdoubleu.com/apps/feeds/api/inbound/mcp"
	"tools.xdoubleu.com/apps/feeds/api/inbound/rpc"
	"tools.xdoubleu.com/apps/feeds/api/inbound/web"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *Feeds) Routes(prefix string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		feedsv1connect.RegisterFeedServiceHandler(s, a.connectHandler())
	})

	web.NewHandler(
		a.Services.Feeds,
		a.Logger,
		a.Config.EmailInboundSecret,
		a.Config.ResendAPIKey != "",
	).Routes(prefix, r)

	web.NewUnsubscribeHandler(a.Services.Email, a.Logger).Routes(prefix, r)
}

// RegisterMCPTools exposes the app's read-only RPCs as MCP tools, scoped to
// the caller.
func (a *Feeds) RegisterMCPTools(srv *mcp.Server) {
	feedsmcp.Register(srv, a.Services.Feeds, a.Logger)
}

func (a *Feeds) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.Services.Feeds, a.Services.Email, a.Logger)
}
