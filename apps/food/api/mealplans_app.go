package food

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	mealplansdb "tools.xdoubleu.com/apps/food/api/internal/mealplans/outbound/postgres"
	"tools.xdoubleu.com/apps/food/api/internal/mealplans/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
)

//go:embed migrations/mealplans/*.sql
var mealplansMigrations embed.FS

type MealPlans struct {
	app.Base
	services *services.Services
}

func NewMealPlans(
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
	return a.ApplyMigrationsFromDir(
		ctx, db, mealplansMigrations, "migrations/mealplans", a.GetName(),
	)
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
