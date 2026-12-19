package factory

import (
	"net/http"

	connectv2 "connectrpc.com/connect/v2"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	iapp "tools.xdoubleu.com/internal/app"
	fconnect "tools.xdoubleu.com/internal/platform/factory/connect"
	fhttp "tools.xdoubleu.com/internal/platform/factory/http"
	fmcp "tools.xdoubleu.com/internal/platform/factory/mcp"
	"tools.xdoubleu.com/wardkeep/webhook"
)

func (a *Factory) Routes(prefix string, mux *http.ServeMux) {
	chats := a.chatSocket()
	deps := &fconnect.Deps{
		Services:      a.services,
		Logger:        a.Logger,
		HeartbeatHold: a.heartbeatHold,
		StepUp:        a.stepUp,
		Chats:         chats,
		Monitor:       a.monitor(),
	}
	receiver := &webhook.Receiver{
		Jobs: a.services.Jobs, Logger: a.Logger, Secret: a.webhookSecret,
	}
	trigger := &fhttp.RoutineTrigger{
		Jobs: a.services.Jobs, Logger: a.Logger, Secret: a.alertSecret,
		SentrySecret: a.sentrySecret,
	}
	repoAlerts := &fhttp.RepoAlerts{
		Jobs: a.services.Jobs, Repos: a.services.Repos, Logger: a.Logger,
	}
	// A repo's webhook authenticates with its own bearer secret (RepoAlerts).
	mux.HandleFunc("POST /"+prefix+"/alerts/{repo}", repoAlerts.Handle)
	// Alertmanager and PostHog sign their deliveries (RoutineTrigger checks it).
	mux.HandleFunc("POST /"+prefix+"/routine-trigger", trigger.Handle)
	// GitHub signs its deliveries (Receiver checks it), so no cookie gate.
	mux.HandleFunc("POST /"+prefix+"/github-webhook", receiver.Handle)
	// The browser's socket is cookie-gated like the RPCs; the runner's carries its
	// device token instead.
	mux.HandleFunc(
		"GET /"+prefix+"/chats/{id}/ws", a.Auth.AppAccess(prefix, chats.Browser))
	mux.HandleFunc("GET /"+prefix+"/chats/{id}/runner", chats.Runner)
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

// RegisterMCPTools exposes the board to agent accounts (docs/product/agents.md).
func (a *Factory) RegisterMCPTools(srv *mcp.Server) {
	fmcp.Register(srv, a.services, a.chatSocket())
}

func (a *Factory) chatSocket() *fhttp.ChatWS {
	a.chatWSOnce.Do(func() {
		a.chatWS = fhttp.NewChatWS(a.Ctx, a.Logger, a.services.Chats, a.services.Runners)
	})
	return a.chatWS
}
