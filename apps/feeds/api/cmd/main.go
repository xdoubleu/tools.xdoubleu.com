// Command feeds serves the Feeds app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	feeds "tools.xdoubleu.com/apps/feeds/api"
	"tools.xdoubleu.com/common/api/clients/connections"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/service"
)

func main() {
	err := service.Run("feeds",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // the old server needs the other settings
			cfg := config.Config{
				EmailInboundDomain: os.Getenv("EMAIL_INBOUND_DOMAIN"),
				EmailInboundSecret: os.Getenv("EMAIL_INBOUND_SECRET"),
				ResendAPIKey:       os.Getenv("RESEND_API_KEY"),
			}
			return feeds.NewStandalone(ctx, l, db, cfg, connections.NewClient(
				os.Getenv("CONNECTIONS_ADDRESS"), os.Getenv("CONNECTIONS_KEY"),
			))
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("feeds stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
