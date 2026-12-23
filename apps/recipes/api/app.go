package recipes

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	recipedb "tools.xdoubleu.com/apps/recipes/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/recipes/api/internal/outbound/videofetch"
	"tools.xdoubleu.com/apps/recipes/api/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/family"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type Recipes struct {
	app.Base
	services *services.Services
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	familyRepo *family.Repository,
) *Recipes {
	//nolint:exhaustruct //services initialised below
	a := &Recipes{
		Base: app.NewBase(
			ctx,
			authService,
			logger,
			cfg,
		),
	}
	a.services = services.New(
		a.Logger,
		recipedb.New(db).Recipes,
		authService,
		familyRepo,
		videofetch.New(cfg.Env != config.ProdEnv),
	)

	return a
}

func (a *Recipes) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Recipes) Start() error {
	return nil
}

func (a *Recipes) GetName() string {
	return "recipes"
}

func (a *Recipes) GetDisplayName() string {
	return "Recipes"
}
