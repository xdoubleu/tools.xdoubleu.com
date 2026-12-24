package food

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	shoppingdb "tools.xdoubleu.com/apps/food/api/internal/shoppinglist/outbound/postgres"
	"tools.xdoubleu.com/apps/food/api/internal/shoppinglist/services"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/app"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
)

//go:embed migrations/shoppinglist/*.sql
var shoppinglistMigrations embed.FS

type ShoppingList struct {
	app.Base
	services *services.Services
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
	a.services = services.New(shoppingdb.New(db), authService, familyRepo)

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
