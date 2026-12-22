package shoppinglist

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/apps/shoppinglist/internal/repositories"
	"tools.xdoubleu.com/apps/shoppinglist/internal/services"
	"tools.xdoubleu.com/internal/app"
	"tools.xdoubleu.com/internal/config"
	"tools.xdoubleu.com/internal/kit/database/postgres"
	"tools.xdoubleu.com/internal/platform/auth"
	"tools.xdoubleu.com/internal/platform/family"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

type ShoppingList struct {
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
	repo := repositories.New(db)
	a.services = services.New(services.Stores{
		Items:      repo,
		Plans:      repo,
		Categories: repo,
		Layouts:    repo,
		Settings:   repo,
	}, authService, familyRepo)

	return a
}

func (a *ShoppingList) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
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
