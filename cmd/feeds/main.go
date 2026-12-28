// Command feeds serves the Feeds app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("feeds",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			return feeds.NewStandalone(ctx, l, db, os.Getenv("EMAIL_INBOUND_DOMAIN"))
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("feeds stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
