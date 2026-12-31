// Package alerts is the deterministic alert bridge: it takes firing alerts from
// Alertmanager, Sentry and PostHog and raises them in Todos and/or Slack.
package alerts

import (
	"context"
	"embed"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	alertjobs "tools.xdoubleu.com/apps/alerts/api/inbound/jobs"
	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/pocketid"
	alertdb "tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/alerts/api/internal/services/ingestkeys"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/factoryboard"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/observability"
	"tools.xdoubleu.com/platform/api/push"
)

// webURL is where people reach Alerts.
const webURL = "https://alerts.xdoubleu.com"

//go:embed migrations/*.sql
var embedMigrations embed.FS

// store is the storage the app needs; postgres.Repository implements it.
type store interface {
	ListRules(ctx context.Context) ([]domain.Rule, error)
	ListEnabledRules(ctx context.Context) ([]domain.Rule, error)
	GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error)
	CreateRule(
		ctx context.Context, id uuid.NullUUID, in domain.RuleInput,
	) (domain.Rule, error)
	UpdateRule(
		ctx context.Context, id uuid.UUID, in domain.RuleInput,
	) (domain.Rule, error)
	DeleteRule(ctx context.Context, id uuid.UUID) error

	ListTodoHooks(ctx context.Context) ([]domain.TodoHook, error)
	GetTodoHook(ctx context.Context, id uuid.UUID) (domain.TodoHook, error)
	TodoHookExists(ctx context.Context, id uuid.UUID) (bool, error)
	CreateTodoHook(
		ctx context.Context, id uuid.NullUUID, name, rawURL string,
	) (domain.TodoHook, error)
	UpdateTodoHook(
		ctx context.Context, id uuid.UUID, name, rawURL string,
	) (domain.TodoHook, error)
	EnsureTodoHook(
		ctx context.Context, id uuid.UUID, name, rawURL string,
	) (domain.TodoHook, error)
	DeleteTodoHook(ctx context.Context, id uuid.UUID) error

	SlackSettings(ctx context.Context) (domain.Settings, error)
	SetSlackWebhook(ctx context.Context, sealed []byte) error
	Seal(plaintext string) ([]byte, error)
	Open(ciphertext []byte) (string, error)

	InsertDelivery(
		ctx context.Context, d domain.Delivery,
	) (domain.Delivery, error)
	ListDeliveries(ctx context.Context, limit int) ([]domain.Delivery, error)
}

// pushNotifier sends a notification to every subscribed device.
type pushNotifier interface {
	NotifyAll(ctx context.Context, n push.Notification) (int, error)
}

// Alerts is the app.
type Alerts struct {
	app.Base
	db           postgres.DB
	settings     Settings
	store        store
	ingestKeys   *ingestkeys.Service
	jobQueue     *jobqueue.JobQueue
	issueSignals *alertjobs.IssueSignalCollectorJob
	push         pushNotifier
}

// New returns the app on db.
func New(
	ctx context.Context, logger *slog.Logger, set Settings, db postgres.DB,
) *Alerts {
	//nolint:exhaustruct // it has settings of its own
	base := app.NewBase(ctx, nil, logger, config.Config{})
	var oauth ingestkeys.OAuth
	publicURL, address := os.Getenv("POCKET_ID_URL"), os.Getenv("POCKET_ID_ADDRESS")
	if publicURL != "" && address != "" {
		oauth = pocketid.NewIngestKeys(
			publicURL, address, webURL+"/settings/ingest/callback",
		)
	}
	const amountOfWorkers = 1
	const jobQueueSize = 4
	a := &Alerts{
		Base:         base,
		db:           db,
		settings:     set,
		store:        alertdb.New(db, set.sealer),
		ingestKeys:   ingestkeys.New(oauth),
		jobQueue:     nil,
		issueSignals: newIssueSignalCollector(set, logger),
		push:         nil,
	}
	if pushSvc := push.FromContext(ctx); pushSvc != nil {
		a.push = pushSvc
	}
	a.jobQueue = jobqueue.NewJobQueue(
		a.Ctx, logger, amountOfWorkers, jobQueueSize, db,
	)
	return a
}

// ApplyMigrations creates the alerts schema and its tables.
func (a *Alerts) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

// Start keeps the system board hook row in step with the deploy and registers
// the scheduled jobs.
func (a *Alerts) Start() error {
	if a.settings.BoardHookURL != "" {
		_, err := a.store.EnsureTodoHook(
			a.Ctx, uuid.MustParse(factoryboard.HookID), "Factory board",
			a.settings.BoardHookURL,
		)
		if err != nil {
			return err
		}
	}
	noop := func(_ string, _ bool, _ *time.Time) {}
	return a.jobQueue.AddJob(
		observability.NewTrackedJob(a.issueSignals, a.db), noop,
	)
}

// Shutdown drains background tasks, then the job queue.
func (a *Alerts) Shutdown(ctx context.Context) error {
	return errors.Join(a.Base.Shutdown(ctx), a.jobQueue.Wait(ctx))
}

// GetName is the app's name.
func (a *Alerts) GetName() string { return "alerts" }

// GetDisplayName is the app's name for people.
func (a *Alerts) GetDisplayName() string { return "Alerts" }
