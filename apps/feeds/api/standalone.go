package feeds

import (
	"context"
	"log/slog"
	"net/http"

	feedshttp "tools.xdoubleu.com/apps/feeds/api/inbound/http"
	"tools.xdoubleu.com/apps/feeds/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/rest"
)

// Standalone is Feeds in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Feeds }

// webURL is where the links in its mails lead.
const webURL = "https://feeds.xdoubleu.com"

// NewStandalone returns Feeds for a program of its own. cfg says where newsletters
// come in; without a domain nobody can add them.
func NewStandalone(
	ctx context.Context,
	logger *slog.Logger,
	db postgres.DB,
	cfg config.Config,
	mail services.Mail,
) Standalone {
	// Always, so that an address someone typed can't lead into our own network.
	cfg.Env = config.ProdEnv
	cfg.WebURL = webURL
	return Standalone{New(ctx, nil, logger, cfg, db, mail)}
}

// Routes adds the plain HTTP API, for the users of feeds, and where newsletters
// come in.
func (s Standalone) Routes(prefix string, r *gate.Router) {
	s.api(r)
	s.Newsletters(prefix, r)
}

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	api := rest.New("Feeds")
	r := gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)
	handler := feedshttp.New(s.Services, s.Logger)
	handler.Managed(api.On(r))
	handler.Owned(api.On(r.Users()))
	on := api.On(r.SignedIn("an app that needs Feeds"))
	handler.ForApps(on)
	s.apps(on)
	return api.Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Feeds")
	handler := feedshttp.New(s.Services, s.Logger)
	handler.Managed(api.On(r))
	handler.Owned(api.On(r.Users()))
	return api
}
