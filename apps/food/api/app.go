package food

import (
	"context"
	"embed"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/food/api/internal/outbound/pocketid"
	foodpg "tools.xdoubleu.com/apps/food/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/food/api/internal/outbound/videofetch"
	"tools.xdoubleu.com/apps/food/api/internal/services"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// appName is the one grant, route prefix and MCP app of all three subjects.
const appName = "food"

// foodURL is where people reach Food.
const foodURL = "https://food.xdoubleu.com"

//go:embed migrations/recipes/*.sql
var recipesMigrations embed.FS

//go:embed migrations/mealplans/*.sql
var mealplansMigrations embed.FS

//go:embed migrations/shoppinglist/*.sql
var shoppinglistMigrations embed.FS

// Families tells who may use what someone owns: whoever is in their family now.
type Families interface {
	// People returns userID and the others in their family, userID first.
	People(ctx context.Context, userID string) ([]string, error)
	// EnsureFamily is only for the categories and stores of the old pages.
	EnsureFamily(ctx context.Context, userID string) (uuid.UUID, error)
}

// Food is the app: recipes, meal plans and the shopping list.
type Food struct {
	app.Base
	services *services.Services
}

func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	families Families,
) *Food {
	repos := foodpg.New(db)
	var calendar services.CalendarOAuth
	publicURL, address := os.Getenv("POCKET_ID_URL"), os.Getenv("POCKET_ID_ADDRESS")
	if publicURL != "" && address != "" {
		calendar = pocketid.NewCalendar(publicURL, address, foodURL+"/calendar/callback")
	}
	return &Food{
		Base: app.NewBase(ctx, authService, logger, cfg),
		services: services.New(
			authService,
			families,
			repos.Recipes,
			videofetch.New(cfg.Env != config.ProdEnv),
			repos.Plans,
			repos.Shopping,
			calendar,
		),
	}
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
