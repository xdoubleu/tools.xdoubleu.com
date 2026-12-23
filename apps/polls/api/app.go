package polls

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	pollsdb "tools.xdoubleu.com/apps/polls/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/polls/api/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Polls struct {
	app.Base
	services *services.Services
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) *Polls {
	//nolint:exhaustruct //services initialised below
	a := &Polls{
		Base: app.NewBase(ctx, authService, logger, cfg),
	}
	a.services = services.New(pollsdb.New(db), authService)

	return a
}

func (a *Polls) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Polls) Start() error {
	return nil
}

func (a *Polls) GetName() string {
	return "polls"
}

func (a *Polls) GetDisplayName() string {
	return "Polls"
}
