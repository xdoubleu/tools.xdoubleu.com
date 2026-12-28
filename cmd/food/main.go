// Command food serves the Food app on its own.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	food "tools.xdoubleu.com/apps/food/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("food",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			// Anything but production may fetch from private addresses.
			//nolint:exhaustruct // Food has no other settings
			cfg := config.Config{Env: config.ProdEnv}
			// Until Family answers this, families come from the shared database.
			families := family.NewFamilyRepository(db)
			return food.Standalone{
				Food: food.New(ctx, nil, l, cfg, db, families),
				Now:  time.Now,
			}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("food stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
