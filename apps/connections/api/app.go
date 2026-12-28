// Package connections keeps the accounts at other services, such as GitHub and
// Todoist. People connect them here; an app asks for the token when it needs one.
package connections

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	connectionshttp "tools.xdoubleu.com/apps/connections/api/inbound/http"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/pocketid"
	connectionsdb "tools.xdoubleu.com/apps/connections/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/sites"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/config"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Connections is the app.
type Connections struct {
	app.Base
	handler *connectionshttp.Handler
}

// New returns the app on db.
func New(
	ctx context.Context, logger *slog.Logger, set Settings, db postgres.DB,
) *Connections {
	accounts := services.New(
		connectionsdb.New(db, set.sealer),
		sites.All(set.address, set.registered, set.Client),
		pocketid.New(set.pocketIDAddress, set.pocketIDKey, set.Client),
		logger,
	)
	return &Connections{
		//nolint:exhaustruct // it has settings of its own
		Base:    app.NewBase(ctx, nil, logger, config.Config{}),
		handler: connectionshttp.New(accounts, logger),
	}
}

func (a *Connections) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Connections) GetName() string { return "connections" }
