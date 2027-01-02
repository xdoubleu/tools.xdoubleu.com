// Command family serves the Family app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	family "tools.xdoubleu.com/apps/family/api"
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/service"
)

func main() {
	err := service.Run("family",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // Family has no settings
			return family.New(ctx, nil, l, config.Config{}, db, connections.NewClient(
				os.Getenv("CONNECTIONS_ADDRESS"), os.Getenv("CONNECTIONS_KEY"),
			))
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("family stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
