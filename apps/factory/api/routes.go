package factory

import (
	connectv2 "connectrpc.com/connect/v2"

	fmcp "tools.xdoubleu.com/apps/factory/api/inbound/mcp"
	fconnect "tools.xdoubleu.com/apps/factory/api/inbound/rpc"
	fhttp "tools.xdoubleu.com/apps/factory/api/inbound/web"
	"tools.xdoubleu.com/apps/factory/api/inbound/webhook"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/mcptools"
)

func (a *Factory) Routes(prefix string, r *gate.Router) {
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
	r.Public("the repo's own secret").
		HandleFunc("POST /"+prefix+"/alerts/{repo}", repoAlerts.Handle)
	r.Public("signed by the sender").
		HandleFunc("POST /"+prefix+"/routine-trigger", trigger.Handle)
	r.Public("signed by GitHub").
		HandleFunc("POST /"+prefix+"/github-webhook", receiver.Handle)
	r.Connect(func(s *connectv2.Server) { fconnect.RegisterAdmin(s, deps) })
	r.SignedIn("anyone may report a problem").Connect(func(s *connectv2.Server) {
		fconnect.RegisterUser(s, deps)
	})
	r.Public("the runner's pairing code or token").Connect(func(s *connectv2.Server) {
		fconnect.RegisterRunner(s, deps)
	})
}

// RegisterMCPTools exposes the board to agent accounts.
func (a *Factory) RegisterMCPTools(t *mcptools.Tools) {
	fmcp.Register(t.Users(), a.services)
}
