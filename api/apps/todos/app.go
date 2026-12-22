package todos

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/todos/internal/repositories"
	"tools.xdoubleu.com/apps/todos/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Todos struct {
	app.Base
	services *services.Services
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) *Todos {
	//nolint:exhaustruct //services initialised below
	a := &Todos{
		Base: app.NewBase(ctx, authService, logger, cfg),
	}
	repo := repositories.New(db)
	a.services = services.New(services.Stores{
		Tasks:    repo,
		Subtasks: repo,
		Projects: repo,
		Labels:   repo,
	}, authService)

	return a
}

func (a *Todos) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Todos) Start() error {
	return nil
}

func (a *Todos) GetName() string {
	return "todos"
}

func (a *Todos) GetDisplayName() string {
	return "Todos"
}
