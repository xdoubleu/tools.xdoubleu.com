package obs

import (
	"context"
	"log/slog"

	"connectrpc.com/connect/v2"

	"tools.xdoubleu.com/gen/observability/v1/observabilityv1connect"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/domain"
	"tools.xdoubleu.com/platform/api/gate"
	"tools.xdoubleu.com/platform/api/github"
	"tools.xdoubleu.com/platform/api/oauthconn"
	"tools.xdoubleu.com/platform/api/reposignals"
	"tools.xdoubleu.com/platform/api/repositories"
	"tools.xdoubleu.com/platform/api/sentryapi"
)

type obsConnectHandler struct {
	deps *Deps
}

var (
	_ observabilityv1connect.ObservabilityServiceHandler = (*obsConnectHandler)(nil)
	_ observabilityv1connect.ConnectionsServiceHandler   = (*obsConnectHandler)(nil)
)

// StorageScanRunner is the slice of the books app TriggerStorageScan needs.
type StorageScanRunner interface {
	StartStorageScan()
}

// UserLookup resolves a user for display.
type UserLookup interface {
	GetByID(ctx context.Context, id string) (*domain.User, error)
}

// Deps is the observability module's slice of the Application: the
// repositories, clients, logger and config its RPCs, MCP tools and admin OAuth
// routes need. main builds it from the wiring it already holds.
type Deps struct {
	Logger                   *slog.Logger
	Config                   config.Config
	AppUsersRepo             UserLookup
	JobRunsRepo              *repositories.JobRunsRepository
	UsageRepo                *repositories.UsageRepository
	StorageRepo              *repositories.StorageSnapshotsRepository
	DBStatsRepo              *repositories.DBStatsRepository
	LogsRepo                 *repositories.LogsRepository
	NotificationSettingsRepo *repositories.NotificationSettingsRepository
	OAuthConnRepo            *oauthconn.OAuthConnectionsRepository
	TransactionLatencyRepo   *repositories.TransactionLatencyRepository

	OAuthState   *oauthconn.StateStore
	GithubClient github.Client
	SentryClient sentryapi.Client
	// Repos lists the registered repos whose Sentry project and red-PR scope
	// the monitoring signals use. Nil, or no repo yet, falls back to the
	// admin-picked GitHub repo and every picked Sentry project.
	Repos reposignals.Source

	// StorageScan starts the scheduled R2 walk on the books job queue, so a
	// request can trigger it without the request budget cutting it.
	StorageScan StorageScanRunner
	// AppNames lists every registered app's name, excluding dashboard, for the
	// unused-apps report.
	AppNames []string
}

// Register adds the ObservabilityService.
func Register(r *gate.Router, d *Deps) {
	r.Connect(func(s *connect.Server) {
		observabilityv1connect.RegisterObservabilityServiceHandler(
			s, &obsConnectHandler{deps: d},
		)
	})
}

// RegisterConnections adds the ConnectionsService.
func RegisterConnections(r *gate.Router, d *Deps) {
	r.Connect(func(s *connect.Server) {
		observabilityv1connect.RegisterConnectionsServiceHandler(
			s, &obsConnectHandler{deps: d},
		)
	})
}
