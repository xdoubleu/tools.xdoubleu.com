package alerts

import (
	"net/http"

	"tools.xdoubleu.com/common/api/access"
	"tools.xdoubleu.com/common/api/gate"
	"tools.xdoubleu.com/common/api/rest"
	"tools.xdoubleu.com/common/api/service"
)

// Routes adds the owned HTTP API and the ingest endpoints.
func (a *Alerts) Routes(_ string, r *gate.Router) {
	a.api(r)
	sender := r.SignedIn("a Pocket ID ingest key")
	sender.HandleFunc("POST /ingest/alertmanager", a.ingestAlertmanager)
	sender.HandleFunc("POST /ingest/sentry", a.ingestSentry)
	sender.HandleFunc("POST /ingest/posthog", a.ingestPosthog)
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
