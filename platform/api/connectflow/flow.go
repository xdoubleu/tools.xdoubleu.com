// Package connectflow serves the browser OAuth connect flow that links the
// observability providers (GitHub, Sentry) to the app.
package connectflow

import (
	"context"
	"log/slog"
	"net/http"

	"golang.org/x/oauth2"

	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/kit/api/contexttools"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

// States issues and consumes the CSRF state that binds a connect attempt to
// the admin who started it.
type States interface {
	New(provider domain.OAuthProvider, userID string) string
	Consume(state string) (domain.OAuthProvider, string, bool)
}

// Connections stores a provider connection.
type Connections interface {
	Upsert(
		ctx context.Context,
		provider domain.OAuthProvider,
		tok *oauth2.Token,
		connectedBy string,
		scopes []string,
	) error
}

// Browser-facing OAuth connect flow for GitHub/Sentry. Plain HTTP, not
// Connect: the start leg 302s to the provider and the callback is the
// provider's redirect. Both legs are ManageAccess-gated; CSRF state binds the
// admin's user ID so connected_by survives the external redirect.

// ConnectProvider is one provider the connect flow can authorize against.
type ConnectProvider struct {
	Provider domain.OAuthProvider
	Conf     func(cfg config.Config) *oauth2.Config
}

// factoryApp uses the connections, so who manages it manages them.
const factoryApp = "factory"

// AdminGate wraps a handler so only people who manage the app reach it.
type AdminGate interface {
	ManageAccess(appName string, next http.HandlerFunc) http.HandlerFunc
}

// ConnectFlow serves the start and callback legs of the provider connect flow.
type ConnectFlow struct {
	Providers map[string]ConnectProvider
	Config    config.Config
	Admin     AdminGate
	State     States
	Conns     Connections
	Logger    *slog.Logger
}

// NewConnectFlow wires the GitHub and Sentry providers.
func NewConnectFlow(
	cfg config.Config,
	admin AdminGate,
	state States,
	conns Connections,
	logger *slog.Logger,
) *ConnectFlow {
	return &ConnectFlow{
		Providers: map[string]ConnectProvider{
			"github": {
				Provider: domain.OAuthProviderGithub,
				Conf: func(c config.Config) *oauth2.Config {
					return github.OAuthConfig(
						c.GithubOAuthClientID,
						c.GithubOAuthClientSecret,
						c.APIURL,
					)
				},
			},
			"sentry": {
				Provider: domain.OAuthProviderSentry,
				Conf: func(c config.Config) *oauth2.Config {
					return sentryapi.OAuthConfig(
						c.SentryOAuthClientID,
						c.SentryOAuthClientSecret,
						c.APIURL,
					)
				},
			},
		},
		Config: cfg,
		Admin:  admin,
		State:  state,
		Conns:  conns,
		Logger: logger,
	}
}

// StartRoute redirects an admin to the provider's consent page.
func (f *ConnectFlow) StartRoute() http.HandlerFunc {
	return f.Admin.ManageAccess(factoryApp, func(w http.ResponseWriter, r *http.Request) {
		def, ok := f.Providers[r.PathValue("provider")]
		if !ok {
			http.NotFound(w, r)
			return
		}

		user := contexttools.GetValue[domain.User](
			r.Context(),
			constants.UserContextKey,
		)
		state := f.State.New(def.Provider, user.ID)
		authURL := def.Conf(f.Config).AuthCodeURL(state, oauth2.AccessTypeOffline)
		http.Redirect(w, r, authURL, http.StatusFound)
	})
}

// CallbackRoute exchanges the provider's code and stores the connection.
func (f *ConnectFlow) CallbackRoute() http.HandlerFunc {
	return f.Admin.ManageAccess(factoryApp, func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("provider")
		def, ok := f.Providers[name]
		if !ok {
			http.NotFound(w, r)
			return
		}

		provider, userID, ok := f.State.Consume(r.URL.Query().Get("state"))
		if !ok || provider != def.Provider {
			http.Error(w, "invalid or expired oauth state", http.StatusBadRequest)
			return
		}

		conf := def.Conf(f.Config)
		code := r.URL.Query().Get("code")
		tok, err := conf.Exchange(r.Context(), code)
		if err != nil {
			f.Logger.ErrorContext(r.Context(), "oauth exchange failed",
				slog.String("provider", name), slog.Any("error", err))
			http.Redirect( //nolint:gosec // WebURL is config; name is a known provider
				w, r, f.Config.WebURL+"/monitoring/connections?oauth_error="+name,
				http.StatusFound,
			)
			return
		}

		if storeErr := f.Conns.Upsert(
			r.Context(), def.Provider, tok, userID, conf.Scopes,
		); storeErr != nil {
			f.Logger.ErrorContext(r.Context(), "failed to store oauth connection",
				slog.String("provider", name), slog.Any("error", storeErr))
			http.Error(w, "failed to store connection", http.StatusInternalServerError)
			return
		}

		http.Redirect( //nolint:gosec // WebURL is config; name is a known provider
			w, r, f.Config.WebURL+"/monitoring/connections?oauth_connected="+name,
			http.StatusFound,
		)
	})
}
