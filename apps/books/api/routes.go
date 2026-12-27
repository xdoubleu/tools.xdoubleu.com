package books

import (
	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	booksmcp "tools.xdoubleu.com/apps/books/api/inbound/mcp"
	"tools.xdoubleu.com/apps/books/api/inbound/rpc"
	booksserver "tools.xdoubleu.com/apps/books/api/inbound/web"
	booksv1connect "tools.xdoubleu.com/gen/books/v1/booksv1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *Books) booksRoutes(prefix string, r *gate.Router) {
	r.Users().HandleFunc(
		"GET /"+prefix+"/api/progress", a.services.WebSocket.Handler(),
	)

	handler := a.connectHandler()
	r.Users().Connect(func(s *connectv2.Server) {
		booksv1connect.RegisterLibraryServiceHandler(s, handler)
		booksv1connect.RegisterBookFilesServiceHandler(s, handler)
		booksv1connect.RegisterKoboServiceHandler(s, handler)
	})
	r.Connect(func(s *connectv2.Server) {
		booksv1connect.RegisterCatalogServiceHandler(s, handler)
	}, booksv1connect.CatalogServiceImportBooksProcedure)
}

func (a *Books) Routes(prefix string, r *gate.Router) {
	a.booksRoutes(prefix, r)
	booksserver.New(a.services, a.kobo, a.Logger).Register(prefix, r)
}

// RegisterMCPTools exposes the books app's read-only RPCs on the combined apps
// MCP server. Every tool returns the calling user's own library data.
func (a *Books) RegisterMCPTools(srv *mcp.Server) {
	booksmcp.Register(
		srv,
		a.services,
		a.clients.PublicAPIBaseURL,
	)
}

func (a *Books) connectHandler() *rpc.Handler {
	return rpc.NewHandler(a.services, a.Logger, a.clients.PublicAPIBaseURL)
}
