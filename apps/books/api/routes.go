package books

import (
	"context"

	bookshttp "tools.xdoubleu.com/apps/books/api/inbound/http"
	booksmcp "tools.xdoubleu.com/apps/books/api/inbound/mcp"
	booksserver "tools.xdoubleu.com/apps/books/api/inbound/web"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/rest"
)

func (a *Books) booksRoutes(prefix string, r *gate.Router) {
	r.Users().HandleFunc(
		"GET /"+prefix+"/api/progress", a.services.WebSocket.Handler(),
	)
}

func (a *Books) Routes(prefix string, r *gate.Router) {
	a.booksRoutes(prefix, r)
	booksserver.New(a.services, a.kobo, a.Logger).Register(prefix, r)
}

// RoutesForApps adds what the apps that need Books may ask on someone's behalf,
// and what Taste needs to read and write someone's reading.
func (a *Books) RoutesForApps(r *gate.Router) {
	api := rest.New("Books")
	on := api.On(r.SignedIn("an app that needs Books"))
	bookshttp.New(a.services, nil, a.Logger).ForApps(on)
	a.apps(on)
}

// Covers adds only the covers of books, for pages of other apps that show them.
func (a *Books) Covers(prefix string, r *gate.Router) {
	booksserver.New(a.services, a.kobo, a.Logger).Covers(prefix, r)
}

// RegisterMCPTools adds the tools for a server that has the same users as this app.
func (a *Books) RegisterMCPTools(t *mcptools.Tools) {
	a.ToolsFor(func(_ context.Context, userID string) (string, error) {
		return userID, nil
	}).RegisterMCPTools(t)
}

// Tools are Books' tools for Claude and other programs, which can only read.
type Tools struct {
	app     *Books
	account booksmcp.Account
}

// ToolsFor returns the tools; account says who a user of the server is in Books.
func (a *Books) ToolsFor(account booksmcp.Account) Tools {
	return Tools{app: a, account: account}
}

// RegisterMCPTools adds the tools.
func (t Tools) RegisterMCPTools(add *mcptools.Tools) {
	booksmcp.Register(
		add, t.app.services, t.app.clients.PublicAPIBaseURL, t.account,
	)
}
