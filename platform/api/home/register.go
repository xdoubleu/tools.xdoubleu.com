package home

import (
	"log/slog"
	"net/http"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/gen/home/v1/homev1connect"
	iapp "tools.xdoubleu.com/platform/api/app"
)

// Register mounts the home summary RPC behind the shared access gate. Each
// block is still filtered per app inside the service.
func Register(
	mux *http.ServeMux,
	logger *slog.Logger,
	gate iapp.Gate,
	sources Sources,
) {
	iapp.MountConnect(mux, logger, gate, func(s *connect.Server) {
		homev1connect.RegisterHomeServiceHandler(s, NewHandler(NewService(logger, sources)))
	})
}
