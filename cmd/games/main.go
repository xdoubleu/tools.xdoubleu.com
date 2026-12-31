// Command games serves the Games app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("games",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			return games.Standalone{Games: games.New(ctx, nil, l, configFromEnv(), db)}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("games stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func configFromEnv() config.Config {
	//nolint:exhaustruct // only the keys it asks are set
	return config.Config{
		SteamAPIKey:         os.Getenv("GAMES_STEAM_API_KEY"),
		ConnectionsAddress:  os.Getenv("CONNECTIONS_ADDRESS"),
		GamesConnectionsKey: os.Getenv("CONNECTIONS_KEY"),
	}
}
