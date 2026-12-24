package food

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	mealplansdb "tools.xdoubleu.com/apps/food/api/internal/mealplans/outbound/postgres"
	plansvc "tools.xdoubleu.com/apps/food/api/internal/mealplans/services"
	recipedb "tools.xdoubleu.com/apps/food/api/internal/recipes/outbound/postgres"
	"tools.xdoubleu.com/apps/food/api/internal/recipes/outbound/videofetch"
	recipesvc "tools.xdoubleu.com/apps/food/api/internal/recipes/services"
	shoppingdb "tools.xdoubleu.com/apps/food/api/internal/shoppinglist/outbound/postgres"
	shoppingsvc "tools.xdoubleu.com/apps/food/api/internal/shoppinglist/services"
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
	services *recipesvc.Services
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
	a.services = recipesvc.New(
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

//go:embed migrations/mealplans/*.sql
var mealplansMigrations embed.FS

type MealPlans struct {
	app.Base
	services *plansvc.Services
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
	a.services = plansvc.New(a.Logger, mealplansdb.New(db).Plans, authService, familyRepo)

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

//go:embed migrations/shoppinglist/*.sql
var shoppinglistMigrations embed.FS

type ShoppingList struct {
	app.Base
	services *shoppingsvc.Services
}

func NewShoppingList(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	familyRepo *family.Repository,
) *ShoppingList {
	//nolint:exhaustruct //services initialised below
	a := &ShoppingList{
		Base: app.NewBase(
			ctx,
			authService,
			logger,
			cfg,
		),
	}
	a.services = shoppingsvc.New(shoppingdb.New(db), authService, familyRepo)

	return a
}

func (a *ShoppingList) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromDir(
		ctx, db, shoppinglistMigrations, "migrations/shoppinglist", a.GetName(),
	)
}

func (a *ShoppingList) Start() error {
	return nil
}

func (a *ShoppingList) GetName() string {
	return "shoppinglist"
}

func (a *ShoppingList) GetDisplayName() string {
	return "Shopping List"
}
