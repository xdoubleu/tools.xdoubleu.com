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
			cfg := configFromEnv()
			families := family.NewClient(
				os.Getenv("FAMILY_ADDRESS"), os.Getenv("FAMILY_KEY"),
			)
			return movies.Standalone{Movies: movies.New(ctx, nil, l, cfg, db, families)}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("movies stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func configFromEnv() config.Config {
	//nolint:exhaustruct // the key to TMDB is its only setting
	return config.Config{TMDBAPIKey: os.Getenv("MOVIES_TMDB_API_KEY")}
}
