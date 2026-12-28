package main

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/justinas/alice"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"

	"tools.xdoubleu.com/gen/books/v1/booksv1connect"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/kit/api/constants"
	"tools.xdoubleu.com/platform/api/access"
	"tools.xdoubleu.com/platform/api/account"
	"tools.xdoubleu.com/platform/api/communication/httptools"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/home"
	"tools.xdoubleu.com/platform/api/identity/adapters"
	"tools.xdoubleu.com/platform/api/identity/agentaccounts"
	accountsconnect "tools.xdoubleu.com/platform/api/identity/agentaccounts/connect"
	"tools.xdoubleu.com/platform/api/identity/oauth2as"
	oauth2http "tools.xdoubleu.com/platform/api/identity/oauth2as/http"
	"tools.xdoubleu.com/platform/api/identity/pocketid"
	pocketidadapters "tools.xdoubleu.com/platform/api/identity/pocketid/adapters"
	platformmcp "tools.xdoubleu.com/platform/api/mcp"
	"tools.xdoubleu.com/platform/api/mcptools"
	"tools.xdoubleu.com/platform/api/middleware"
	"tools.xdoubleu.com/platform/api/obs"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/slack"
)

// maxRequestBodyBytes bounds every request body, e.g. inbound newsletter
// emails and CSV imports; book files upload straight to R2.
const maxRequestBodyBytes = 10 << 20

func (app *Application) Routes() http.Handler {
	return app.middleware().Then(app.mux())
}

// mux registers every route, without the middleware chain.
func (app *Application) mux() *http.ServeMux {
	mux := http.NewServeMux()
	app.serviceRoutes(mux)
	app.ownRoutes(mux)
	app.platform.Routes(mux, app.logger, app.auth)
	app.apps.Without(app.disabledApps).Routes(mux, app.logger, app.auth)
	app.disabledApps.Mount(mux)
	return mux
}

// agentAccounts are the accounts unattended agents sign in with.
func (app *Application) agentAccounts() *agentaccounts.Store {
	return agentaccounts.NewStore(
		app.db, app.auth.InvalidateUserCache, mcptools.ObservabilityGrant,
	)
}

// ownRoutes adds the platform's own pages, behind the same gate as the apps, and
// returns them.
func (app *Application) ownRoutes(mux *http.ServeMux) []gate.Route {
	pages := gate.New(mux, app.logger, app.auth, access.Of("tools"))
	app.platformPages(pages)
	connections := gate.New(mux, app.logger, app.auth, access.Of("connections"))
	app.connectionPages(connections)
	return slices.Concat(pages.Routes(), connections.Routes())
}

func (app *Application) platformPages(r *gate.Router) {
	account.Register(r, app.accountDeps())
	home.Register(r, app.logger, app.homeSources)
	var notifier agentaccounts.Notifier
	if send := app.slackNotify(); send != nil {
		notifier = adapters.SlackNotifier{Send: send}
	}
	accountsconnect.Register(r,
		agentaccounts.NewService(
			app.agentAccounts(),
			adapters.StepUp{Auth: app.auth},
			family.NewFamilyRepository(app.db),
			notifier,
		),
	)
	obs.Register(r, app.obsDeps())
}

// connectionPages manage the platform's connections to other services.
func (app *Application) connectionPages(r *gate.Router) {
	obs.RegisterConnections(r, app.obsDeps())
	r.HandleFunc("GET /admin/oauth/{provider}/start", app.oauthConnect.StartRoute())
	r.HandleFunc(
		"GET /admin/oauth/{provider}/callback", app.oauthConnect.CallbackRoute(),
	)
}

// serviceRoutes adds what has no person's session to check: signing in, tokens
// for programs, discovery and health.
func (app *Application) serviceRoutes(mux *http.ServeMux) {
	agents := app.agentAccounts()

	// MCP behind OAuth 2.1 Bearer auth. The protected-resource metadata is public
	// for discovery.
	appsPRM := mcpauth.ProtectedResourceMetadataHandler(
		app.mcpResource().ResourceMetadataFor(appsMCPPath, "tools.xdoubleu.com apps"),
	)
	mux.Handle(appsResourceMetadataPath, appsPRM)
	mux.Handle(platformmcp.RootResourceMetadataPath, appsPRM)
	mux.Handle(appsMCPPath, app.appsMCPRoute())
	mux.Handle(platformmcp.GatewayPath, platformmcp.GatewayRoute(
		app.config.MCPGatewayKey, pocketidadapters.NewLinks(app.db), app.appsMCPHandler(),
	))
	// RFC 9728 path-insertion alias: clients insert /.well-known/... before the
	// resource path ("/api"), so register that URL too.
	mux.Handle(
		"/.well-known/oauth-protected-resource/api"+appsMCPPath, appsPRM,
	)

	// Embedded OAuth 2.1 authorization server.
	sessionUser := oauth2http.NewSessionUserResolver(
		adapters.Sessions{Sessions: app.auth, Users: app.appUsersRepo},
	)
	authz := oauth2as.NewAuthorizer(
		adapters.Delegations{Store: agents},
		adapters.Users{Repo: app.appUsersRepo},
		app.oauth2as.Store,
		app.config.OAuthHMACSecret,
		oauth2as.SystemClock{},
		app.logger,
	)
	metadata := oauth2http.MetadataHandler(app.config.AuthIssuer)
	authorize := oauth2http.AuthorizeHandler(
		app.oauth2as.Provider, app.config.WebURL,
		sessionUser, authz, app.oauth2as.OIDCKeyID(), app.logger,
	)
	mux.HandleFunc("GET "+oauth2as.AuthorizePath, authorize)
	mux.HandleFunc("POST "+oauth2as.AuthorizePath, authorize)
	mux.HandleFunc(
		"POST "+oauth2as.TokenPath,
		oauth2http.TokenHandler(
			app.oauth2as.Provider,
			oauth2as.NewMachineSubjects(agents.ClientSubject),
			app.logger,
		),
	)
	mux.HandleFunc(
		"POST "+oauth2as.RegisterPath,
		oauth2http.RegisterHandler(app.oauth2as.Store, app.logger),
	)
	mux.HandleFunc(
		"GET "+oauth2as.ConsentInfoPath, oauth2http.ConsentInfoHandler(
			app.oauth2as.Store, authz, sessionUser,
		),
	)
	mux.HandleFunc("GET "+oauth2as.MetadataPath, metadata)
	// Same path-insertion alias for AuthIssuer's path.
	mux.HandleFunc(
		"GET "+oauth2as.MetadataPath+"/api", metadata,
	)
	// OIDC discovery and the JWKS relying parties use to verify ID tokens.
	mux.HandleFunc("GET "+oauth2as.OpenIDConfigurationPath, metadata)
	mux.HandleFunc("GET "+oauth2as.OpenIDConfigurationPath+"/api", metadata)
	mux.HandleFunc(
		"GET "+oauth2as.JWKSPath, oauth2as.JWKSHandler(app.oauth2as.OIDCKey),
	)

	if app.pocketID != nil {
		mux.HandleFunc("GET "+pocketid.StartPath, app.pocketID.Start)
		mux.HandleFunc("GET "+pocketid.CallbackPath, app.pocketID.Callback)
	}

	mux.HandleFunc("GET /api/version", app.versionHandler)
	mux.HandleFunc("GET "+healthPath, app.healthHandler)
	mux.Handle(
		"GET "+observability.MetricsPath,
		observability.MetricsHandler(app.config.ObservabilityIngestSecret),
	)
}

// middleware is the chain in front of every route.
func (app *Application) middleware() alice.Chain {
	allowedOrigins := []string{app.config.WebURL}
	for _, a := range app.services() {
		if d := a.GetDomain(); d != "" {
			allowedOrigins = append(allowedOrigins, "https://"+d)
		}
	}

	var (
		handlers []alice.Constructor
		err      error
	)

	if app.config.Throttle {
		handlers, err = middleware.DefaultWithSentry(
			app.logger,
			allowedOrigins,
			app.config.Env,
			"connect-protocol-version",
			"connect-timeout-ms",
		)
		if err != nil {
			panic(err)
		}
	} else {
		handlers = middleware.Minimal(app.logger)
	}

	handlers = append(
		handlers,
		securityHeadersMiddleware,
		originCheckMiddleware(allowedOrigins),
		middleware.MaxBodyBytes(maxRequestBodyBytes),
	)
	// usageMiddleware runs after domainMiddleware so custom-domain requests
	// are already rewritten to /<app>/… before their labels are derived.
	handlers = append(handlers, app.domainMiddleware, app.usageMiddleware)
	// Budget copies the request (WithContext), so RequestDuration must come
	// after it and hand the mux that same copy: the mux sets Pattern on it, and
	// RequestDuration labels with r.Pattern for the RequestP95High alert rule.
	// Nothing may copy the request between RequestDuration and the mux.
	handlers = append(handlers, httptools.Budget(app.logger, isLongRequest))
	handlers = append(handlers, middleware.RequestDuration())
	return alice.New(handlers...)
}

// isLongRequest marks the routes that legitimately outlast
// httptools.RequestBudget: FinalizeBookUpload streams up to 250 MB from R2,
// MCP tool calls wait on external APIs,
// and the runner's Heartbeat and ClaimJob are held open for 20 seconds.
func isLongRequest(r *http.Request) bool {
	return r.URL.Path == booksv1connect.BookFilesServiceFinalizeBookUploadProcedure ||
		r.URL.Path == appsMCPPath ||
		r.URL.Path == factoryv1connect.RunnerServiceHeartbeatProcedure ||
		r.URL.Path == factoryv1connect.RunnerServiceClaimJobProcedure
}

func (app *Application) domainMiddleware(next http.Handler) http.Handler {
	domainToApp := make(map[string]App)
	for _, a := range app.services() {
		if d := a.GetDomain(); d != "" {
			domainToApp[d] = a
		}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.IndexByte(host, ':'); i != -1 {
			host = host[:i]
		}

		if a, ok := domainToApp[host]; ok {
			originalPath := r.URL.Path
			prefix := "/" + a.GetName()
			if r.URL.Path == "/" {
				r.URL.Path = prefix + "/"
			} else {
				r.URL.Path = prefix + r.URL.Path
			}

			ctx := context.WithValue(
				r.Context(),
				constants.AppDisplayNameContextKey,
				a.GetDisplayName(),
			)
			ctx = context.WithValue(ctx, constants.OriginalPathContextKey, originalPath)
			r = r.WithContext(ctx)
		}

		next.ServeHTTP(w, r)
	})
}

// slackNotify posts to the factory's Slack webhook, or is nil when none is set.
func (app *Application) slackNotify() func(ctx context.Context, text string) {
	sender := slack.New(app.config.FactorySlackWebhookURL, app.logger)
	if sender == nil {
		return nil
	}
	return sender.Notify
}
