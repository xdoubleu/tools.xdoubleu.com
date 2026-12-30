package feeds

import (
	"context"

	connectv2 "connectrpc.com/connect/v2"

	feedshttp "tools.xdoubleu.com/apps/feeds/api/inbound/http"
	feedsmcp "tools.xdoubleu.com/apps/feeds/api/inbound/mcp"
	"tools.xdoubleu.com/apps/feeds/api/inbound/rpc"
	"tools.xdoubleu.com/apps/feeds/api/inbound/web"
	"tools.xdoubleu.com/gen/feeds/v1/feedsv1connect"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

func (a *Feeds) Routes(prefix string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		feedsv1connect.RegisterFeedServiceHandler(s, a.connectHandler())
	})

	a.Newsletters(prefix, r)
}

// RoutesForApps adds what the apps that need Feeds may ask on someone's behalf,
// and what Taste needs to read someone's feeds.
func (a *Feeds) RoutesForApps(r *gate.Router) {
	api := rest.New("Feeds")
	on := api.On(r.SignedIn("an app that needs Feeds"))
	feedshttp.New(a.Services, a.Logger).ForApps(on)
	a.apps(on)
}

// Newsletters adds where newsletters come in.
func (a *Feeds) Newsletters(prefix string, r *gate.Router) {
	web.NewHandler(
		a.Services.Feeds,
		a.Logger,
		a.Config.EmailInboundSecret,
		a.Config.ResendAPIKey != "",
	).Routes(prefix, r)
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Feeds) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// Tools are Feeds' tools for Claude and other programs, which can only read.
type Tools struct {
	app     *Feeds
	account feedsmcp.Account
}

// ToolsFor returns the tools; account says who a user of the server is in Feeds.
func (a *Feeds) ToolsFor(account feedsmcp.Account) Tools {
	return Tools{app: a, account: account}
}

// RegisterMCPTools adds the tools.
func (t Tools) RegisterMCPTools(add *mcptools.Tools) {
	feedsmcp.Register(add.Users(), t.app.Services.Feeds, t.app.Logger, t.account)
}

func (a *Feeds) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.Services.Feeds, a.Services.Email, a.Logger)
}
