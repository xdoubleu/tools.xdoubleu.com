// Command connections serves the Connections app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	connections "tools.xdoubleu.com/apps/connections/api"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	if err := run(); err != nil {
		slog.Error("connections stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	set, err := connections.ReadSettings(os.Getenv)
	if err != nil {
		return err
	}
	return service.Run("connections",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			return connections.New(ctx, l, set, db)
		},
		os.Args[1:]...,
	)
}
