package connections

import (
	"net/http"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
	"tools.xdoubleu.com/platform/api/service"
)

// Routes adds what visitors can do: whoever has an app that needs a connection
// with their own, and only admins with the platform's and the Slack channels.
func (a *Connections) Routes(_ string, r *gate.Router) {
	a.forVisitors(r)
	if a.slackEvents != nil {
		r.Public("only what Slack signed counts").
			Handle("POST /slack/events", a.slackEvents)
	}
}

func (a *Connections) forVisitors(r *gate.Router) *rest.API {
	api := rest.New("Connections")
	a.handler.Personal(api.On(r.Users()))
	a.handler.Platform(api.On(r))
	a.handler.Channels(api.On(r))
	return api
}

// RoutesForApps adds what the apps that need a connection or send messages can
// ask.
func (a *Connections) RoutesForApps(r *gate.Router) {
	a.handler.ForApps(
		rest.New("Connections").On(r.SignedIn("an app that needs Connections")),
	)
}

// Describe returns the OpenAPI description of the routes of both.
func (a *Connections) Describe() ([]byte, error) {
	router := gate.New(
		http.NewServeMux(), a.Logger, service.Visitor{}, access.Of(a.GetName()),
	)
	api := a.forVisitors(router)
	a.handler.ForApps(api.On(router))
	return api.Describe()
}
