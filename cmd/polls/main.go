// Command polls serves the Polls app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	polls "tools.xdoubleu.com/apps/polls/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("polls",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // Polls has no settings
			return polls.New(ctx, nil, l, config.Config{}, db)
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("polls stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
