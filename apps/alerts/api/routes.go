package alerts

import (
	"net/http"

	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
	"tools.xdoubleu.com/platform/api/service"
)

// Routes adds the owned HTTP API and the public ingest endpoints.
func (a *Alerts) Routes(_ string, r *gate.Router) {
	a.api(r)
	sender := r.Public("signed by the sender")
	sender.HandleFunc("POST /alerts/ingest/alertmanager", a.ingestAlertmanager)
	sender.HandleFunc("POST /alerts/ingest/sentry", a.ingestSentry)
	sender.HandleFunc("POST /alerts/ingest/posthog", a.ingestPosthog)
}

// Describe returns the OpenAPI description of the owned HTTP API.
func (a *Alerts) Describe() ([]byte, error) {
	return a.api(gate.New(
		http.NewServeMux(), a.Logger, service.Visitor{}, access.Of(a.GetName()),
	)).Describe()
}

func (a *Alerts) api(r *gate.Router) *rest.API {
	api := rest.New("Alerts")
	owned := api.On(r.Users())
	a.rulesRoutes(owned)
	a.hooksRoutes(owned)
	a.settingsRoutes(owned)
	a.deliveriesRoutes(owned)
	return api
}
