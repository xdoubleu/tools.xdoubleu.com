package mealplans

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	mealplansdb "tools.xdoubleu.com/apps/mealplans/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/mealplans/api/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/family"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type MealPlans struct {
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
) *MealPlans {
	//nolint:exhaustruct //services initialised below
	a := &MealPlans{
		Base: app.NewBase(
			ctx,
			authService,
			logger,
			cfg,
		),
	}
	a.services = services.New(a.Logger, mealplansdb.New(db).Plans, authService, familyRepo)

	return a
}

func (a *MealPlans) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *MealPlans) Start() error {
	return nil
}

func (a *MealPlans) GetName() string {
	return "mealplans"
}

func (a *MealPlans) GetDisplayName() string {
	return "Meal Plans"
}
