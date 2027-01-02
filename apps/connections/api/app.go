// Package connections keeps the accounts at other services, such as GitHub and
// Steam. People connect them here; an app asks for the token when it needs one.
// It also sends the apps' mail.
package connections

import (
	"context"
	"embed"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	connectionshttp "tools.xdoubleu.com/apps/connections/api/inbound/http"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/pocketid"
	connectionsdb "tools.xdoubleu.com/apps/connections/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/connections/api/internal/outbound/sites"
	"tools.xdoubleu.com/apps/connections/api/internal/services"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/clients/mailer"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Connections is the app.
type Connections struct {
	app.Base
	accounts *services.Accounts
	handler  *connectionshttp.Handler
}

// New returns the app on db.
func New(
	ctx context.Context, logger *slog.Logger, set Settings, db postgres.DB,
) *Connections {
	people := pocketid.New(
		set.pocketIDAddress, set.pocketIDResource,
		set.pocketIDClientID, set.pocketIDClientSecret, set.Client,
	)
	accounts := services.New(
		connectionsdb.New(db, set.sealer),
		sites.All(set.address, set.registered, set.Client),
		people,
		logger,
	)
	//nolint:exhaustruct // it has settings of its own
	base := app.NewBase(ctx, nil, logger, config.Config{})
	mail := mailer.New(set.mailKey, set.mailFrom, "")
	messages := services.NewNotifications(mail, people, logger)
	return &Connections{
		Base: base, accounts: accounts,
		handler: connectionshttp.New(accounts, messages, logger),
	}
}

// DisconnectLeavers looks again and again, until ctx ends, for people who left the
// apps that needed their accounts. Those apps get no token the moment someone
// leaves; this also deletes what is left.
func (a *Connections) DisconnectLeavers(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := a.accounts.DisconnectLeavers(ctx); err != nil {
			a.Logger.ErrorContext(ctx, "could not check who left",
				slog.Any("error", err))
		}
	}
}

func (a *Connections) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Connections) GetName() string { return "connections" }
