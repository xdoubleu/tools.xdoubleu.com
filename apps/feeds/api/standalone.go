package feeds

import (
	"context"
	"log/slog"
	"net/http"

	feedshttp "tools.xdoubleu.com/apps/feeds/api/inbound/http"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mailer"
	"tools.xdoubleu.com/platform/api/notifications"
	"tools.xdoubleu.com/platform/api/rest"
)

// Standalone is Feeds in a program of its own: only the plain HTTP API, without
// what the old server still serves.
type Standalone struct{ *Feeds }

// NewStandalone returns Feeds for a program of its own. Newsletters get an address
// at mailDomain; without one, nobody can add them. It sends no mail itself.
func NewStandalone(
	ctx context.Context, logger *slog.Logger, db postgres.DB, mailDomain string,
) Standalone {
	//nolint:exhaustruct // the old server needs the other settings
	cfg := config.Config{
		// Always, so that an address someone typed can't lead into our own network.
		Env:                config.ProdEnv,
		EmailInboundDomain: mailDomain,
	}
	noMail := notifications.New(ctx, logger, mailer.New("", "", ""))
	users := account.NewAppUsersRepository(db)
	return Standalone{New(ctx, nil, logger, cfg, db, noMail, users)}
}

// Routes adds the plain HTTP API, for the users of feeds.
func (s Standalone) Routes(_ string, r *gate.Router) { s.api(r) }

// Describe returns the OpenAPI description of the routes.
func (s Standalone) Describe() ([]byte, error) {
	return s.api(gate.New(
		http.NewServeMux(), s.Logger, s.SignIn(), access.Of(s.GetName()),
	)).Describe()
}

// api adds the routes to r and returns their description.
func (s Standalone) api(r *gate.Router) *rest.API {
	api := rest.New("Feeds")
	feedshttp.New(s.Services, s.Logger).Owned(api.On(r.Users()))
	return api
}
