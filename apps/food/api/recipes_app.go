package food

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	recipedb "tools.xdoubleu.com/apps/food/api/internal/recipes/outbound/postgres"
	"tools.xdoubleu.com/apps/food/api/internal/recipes/outbound/videofetch"
	"tools.xdoubleu.com/apps/food/api/internal/recipes/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
)

//go:embed migrations/recipes/*.sql
var recipesMigrations embed.FS

type Recipes struct {
	app.Base
	services *services.Services
}

func NewRecipes(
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
	return a.ApplyMigrationsFromDir(
		ctx, db, recipesMigrations, "migrations/recipes", a.GetName(),
	)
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
