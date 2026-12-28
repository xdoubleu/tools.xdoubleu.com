// Command movies serves the Movies app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	movies "tools.xdoubleu.com/apps/movies/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("movies",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // the key to TMDB is its only setting
			cfg := config.Config{TMDBAPIKey: os.Getenv("TMDB_API_KEY")}
			// Until Family answers this, families come from the shared database.
			families := family.NewFamilyRepository(db)
			return movies.Standalone{Movies: movies.New(ctx, nil, l, cfg, db, families)}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("movies stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
