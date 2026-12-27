package taste

import (
	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	tastemcp "tools.xdoubleu.com/apps/taste/api/inbound/mcp"
	"tools.xdoubleu.com/apps/taste/api/inbound/rpc"
	"tools.xdoubleu.com/gen/taste/v1/tastev1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

func (a *Taste) Routes(_ string, r *gate.Router) {
	r.Users().Connect(func(s *connectv2.Server) {
		tastev1connect.RegisterTasteServiceHandler(
			s,
			a.handler(),
		)
	})
}

func (a *Taste) handler() *rpc.Handler {
	return rpc.NewHandler(a.services, a.jobQueue)
}

// RegisterMCPTools exposes the consumption log and its stats, scoped to the
// caller.
func (a *Taste) RegisterMCPTools(srv *mcp.Server) {
	tastemcp.Register(srv, a.services)
}
