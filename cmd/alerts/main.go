// Command alerts serves the Alerts bridge on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	alerts "tools.xdoubleu.com/apps/alerts/api"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	if err := run(); err != nil {
		slog.Error("alerts stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	set, err := alerts.ReadSettings(os.Getenv)
	if err != nil {
		return err
	}
	return service.Run("alerts",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			return alerts.New(ctx, l, set, db)
		},
		os.Args[1:]...,
	)
}
