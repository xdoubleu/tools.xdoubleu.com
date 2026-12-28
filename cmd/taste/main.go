// Command taste serves the Taste app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("taste",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			// Until the other apps answer what someone read, played and watched,
			// there is nothing to write a profile or picks from: it runs without
			// their catalogs and without a model.
			//nolint:exhaustruct // see above
			cfg, catalogs := config.Config{}, taste.Catalogs{}
			// Until Family answers this, families come from the shared database.
			families := family.NewFamilyRepository(db)
			return taste.Standalone{
				Taste: taste.New(ctx, nil, l, cfg, db, families, nil, catalogs),
			}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("taste stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
