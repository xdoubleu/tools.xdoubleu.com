package factory

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	fmcp "tools.xdoubleu.com/apps/factory/api/inbound/mcp"
	fconnect "tools.xdoubleu.com/apps/factory/api/inbound/rpc"
	fhttp "tools.xdoubleu.com/apps/factory/api/inbound/web"
	"tools.xdoubleu.com/apps/factory/api/inbound/webhook"
	iapp "tools.xdoubleu.com/platform/api/app"
)

func (a *Factory) Routes(prefix string, mux *http.ServeMux) {
	deps := &fconnect.Deps{
		Services:      a.services,
		Logger:        a.Logger,
		HeartbeatHold: a.heartbeatHold,
		StepUp:        a.stepUp,
		Monitor:       a.monitor(),
		WebDir:        a.Config.WebDir,
	}
	receiver := &webhook.Receiver{
		Jobs: a.services.Jobs, CI: a.services.CI, Routines: a.services.Routines,
		Logger: a.Logger, Secret: a.webhookSecret,
	}
	trigger := &fhttp.RoutineTrigger{
		Alerts: a.services.Alerting, Logger: a.Logger, Secret: a.alertSecret,
		SentrySecret: a.sentrySecret,
	}
	repoAlerts := &fhttp.RepoAlerts{
		Alerts: a.services.Alerting, Repos: a.services.Repos, Logger: a.Logger,
	}
	// A repo's webhook authenticates with its own bearer secret (RepoAlerts).
	mux.HandleFunc("POST /"+prefix+"/alerts/{repo}", repoAlerts.Handle)
	// Alertmanager and PostHog sign their deliveries (RoutineTrigger checks it).
	mux.HandleFunc("POST /"+prefix+"/routine-trigger", trigger.Handle)
	// GitHub signs its deliveries (Receiver checks it), so no cookie gate.
	mux.HandleFunc("POST /"+prefix+"/github-webhook", receiver.Handle)
	iapp.MountConnect(
		mux,
		a.Logger,
		func(next http.HandlerFunc) http.HandlerFunc {
			return a.Auth.AppAccess(prefix, next)
		},
		func(s *connectv2.Server) { fconnect.RegisterAdmin(s, deps) },
	)
	// Reports are open to every signed-in user, so only sign-in gates them.
	iapp.MountConnect(mux, a.Logger, a.Auth.Access, func(s *connectv2.Server) {
		fconnect.RegisterUser(s, deps)
	})
	// The runner authenticates itself (pairing code, device token), so this
	// mount has no cookie gate.
	iapp.MountConnect(mux, a.Logger, nil, func(s *connectv2.Server) {
		fconnect.RegisterRunner(s, deps)
	})
}

// RegisterMCPTools exposes the board to agent accounts.
func (a *Factory) RegisterMCPTools(srv *mcp.Server) {
	fmcp.Register(srv, a.services)
}
