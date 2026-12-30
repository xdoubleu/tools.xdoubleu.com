// Package alerts is the deterministic alert bridge: it takes firing alerts from
// Alertmanager, Sentry and PostHog and raises them in Todos and/or Slack.
package alerts

import (
	"context"
	"embed"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/alerts/api/internal/domain"
	"tools.xdoubleu.com/apps/alerts/api/internal/outbound/pocketid"
	alertdb "tools.xdoubleu.com/apps/alerts/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/alerts/api/internal/services/ingestkeys"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/factoryboard"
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

// Alerts is the app.
type Alerts struct {
	app.Base
	settings   Settings
	store      store
	ingestKeys *ingestkeys.Service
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
	return &Alerts{
		Base:       base,
		settings:   set,
		store:      alertdb.New(db, set.sealer),
		ingestKeys: ingestkeys.New(oauth),
	}
}

// ApplyMigrations creates the alerts schema and its tables.
func (a *Alerts) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

// Start keeps the system board hook row in step with the deploy.
func (a *Alerts) Start() error {
	if a.settings.BoardHookURL == "" {
		return nil
	}
	_, err := a.store.EnsureTodoHook(
		a.Ctx, uuid.MustParse(factoryboard.HookID), "Factory board",
		a.settings.BoardHookURL,
	)
	return err
}

// Shutdown stops nothing beyond the process.
func (a *Alerts) Shutdown(context.Context) error { return nil }

// GetName is the app's name.
func (a *Alerts) GetName() string { return "alerts" }

// GetDisplayName is the app's name for people.
func (a *Alerts) GetDisplayName() string { return "Alerts" }
