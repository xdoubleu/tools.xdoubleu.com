// Package gatetest serves an app behind its gate, for tests.
package gatetest

import (
	"net/http"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/kit/logging"
)

// Routable is the interface all apps satisfy for route registration.
type Routable interface {
	Routes(prefix string, r *gate.Router)
	GetName() string
	SignIn() auth.Service
}

// BuildMux serves the app's routes behind its gate.
func BuildMux(a Routable) http.Handler {
	mux := http.NewServeMux()
	a.Routes(a.GetName(), gate.New(
		mux, logging.NewNopLogger(), a.SignIn(), access.Of(a.GetName()),
	))
	return mux
}
