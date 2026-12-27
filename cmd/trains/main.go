// Command trains serves the Trains app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	trains "tools.xdoubleu.com/apps/trains/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("trains",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // only the address, by which iRail can find us
			cfg := config.Config{WebURL: "https://trains.xdoubleu.com"}
			return trains.Standalone{Trains: trains.New(ctx, nil, l, cfg, db)}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("trains stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
