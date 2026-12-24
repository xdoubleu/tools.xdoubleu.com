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

// appName is the one grant, route prefix and MCP app of all three subjects.
const appName = "food"

//go:embed migrations/recipes/*.sql
var recipesMigrations embed.FS

//go:embed migrations/mealplans/*.sql
var mealplansMigrations embed.FS

//go:embed migrations/shoppinglist/*.sql
var shoppinglistMigrations embed.FS

// Food is the app: recipes, meal plans and the shopping list.
type Food struct {
	app.Base
	Recipes      *Recipes
	MealPlans    *MealPlans
	ShoppingList *ShoppingList
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	familyRepo *family.Repository,
) *Food {
	a := &Food{
		Base:         app.NewBase(ctx, authService, logger, cfg),
		Recipes:      nil,
		MealPlans:    nil,
		ShoppingList: nil,
	}
	a.Recipes = &Recipes{services: recipesvc.New(
		logger,
		recipedb.New(db).Recipes,
		authService,
		familyRepo,
		videofetch.New(cfg.Env != config.ProdEnv),
	)}
	a.MealPlans = &MealPlans{
		services: plansvc.New(logger, mealplansdb.New(db).Plans, authService, familyRepo),
	}
	a.ShoppingList = &ShoppingList{
		services: shoppingsvc.New(shoppingdb.New(db), authService, familyRepo),
	}
	return a
}

// ApplyMigrations migrates each subject's schema, upstream subjects first.
func (a *Food) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	for _, m := range []struct {
		files  embed.FS
		schema string
	}{
		{recipesMigrations, "recipes"},
		{mealplansMigrations, "mealplans"},
		{shoppinglistMigrations, "shoppinglist"},
	} {
		err := a.ApplyMigrationsFromDir(
			ctx, db, m.files, "migrations/"+m.schema, m.schema,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *Food) Start() error {
	return nil
}

func (a *Food) GetName() string {
	return appName
}

func (a *Food) GetDisplayName() string {
	return "Food"
}

// Recipes is the recipes subject.
type Recipes struct {
	services *recipesvc.Services
}

// MealPlans is the mealplans subject.
type MealPlans struct {
	services *plansvc.Services
}

// ShoppingList is the shoppinglist subject.
type ShoppingList struct {
	services *shoppingsvc.Services
}
