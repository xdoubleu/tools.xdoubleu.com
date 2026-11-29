package todos

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"

	"tools.xdoubleu.com/apps/todos/connect"
	"tools.xdoubleu.com/gen/todos/v1/todosv1connect"
	iapp "tools.xdoubleu.com/internal/app"
)

func (a *Todos) Routes(prefix string, mux *http.ServeMux) {
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.services.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) {
			todosv1connect.RegisterTodosServiceHandler(
				s,
				connect.NewHandler(a.services.Todos),
			)
		},
	)
}
