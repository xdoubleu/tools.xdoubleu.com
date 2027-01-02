// Command connections serves the Connections app on its own.
package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	connections "tools.xdoubleu.com/apps/connections/api"
	"tools.xdoubleu.com/common/api/service"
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
			app := connections.New(ctx, l, set, db)
			// goroutine: runs for the process lifetime and stops when ctx ends
			go app.DisconnectLeavers(ctx, time.Hour)
			return app
		},
		os.Args[1:]...,
	)
}
