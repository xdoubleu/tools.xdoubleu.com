package family

import (
	"net/http"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
)

// Routes adds what visitors can do: whoever has an app that needs Family.
func (a *Family) Routes(_ string, r *gate.Router) {
	a.handler.ForVisitors(rest.New("Family").On(r.Users()))
}

// RoutesForApps adds what the apps that need Family can ask.
func (a *Family) RoutesForApps(r *gate.Router) {
	a.handler.ForApps(rest.New("Family").On(r.SignedIn("an app that needs Family")))
}

// Describe returns the OpenAPI description of the routes of both.
func (a *Family) Describe() ([]byte, error) {
	api := rest.New("Family")
	on := api.On(gate.New(
		http.NewServeMux(), a.Logger, a.SignIn(), access.Of(a.GetName()),
	))
	a.handler.ForVisitors(on)
	a.handler.ForApps(on)
	return api.Describe()
}
