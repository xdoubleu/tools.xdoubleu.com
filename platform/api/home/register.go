package home

import (
	"log/slog"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/gen/home/v1/homev1connect"
	"tools.xdoubleu.com/platform/api/gate"
)

// Register adds the home summary RPC. The service leaves out the blocks of apps
// the caller doesn't have.
func Register(r *gate.Router, logger *slog.Logger, sources Sources) {
	r.SignedIn("shows only your own apps").Connect(func(s *connect.Server) {
		homev1connect.RegisterHomeServiceHandler(s, NewHandler(NewService(logger, sources)))
	})
}
