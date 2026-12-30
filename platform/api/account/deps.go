package account

import (
	"connectrpc.com/connect/v2"

	accessv1connect "tools.xdoubleu.com/gen/access/v1/accessv1connect"
	authv1connect "tools.xdoubleu.com/gen/auth/v1/authv1connect"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
)

// Deps is the account module's slice of the Application: the auth service,
// its repositories and config the auth/access RPCs need.
type Deps struct {
	Auth     *auth.LocalService
	Config   config.Config
	AppUsers *AppUsersRepository
	// PocketID is nil when signing in with Pocket ID is off.
	PocketID *PocketID
}

// Register adds the account services.
func Register(r *gate.Router, d *Deps) {
	r.Public("signing in; the rest checks the session itself").
		Connect(func(s *connect.Server) {
			authv1connect.RegisterAuthServiceHandler(s, &authConnectHandler{app: d})
		})
	r.Connect(func(s *connect.Server) {
		accessv1connect.RegisterAccessServiceHandler(s, &accessConnectHandler{app: d})
	})
}
