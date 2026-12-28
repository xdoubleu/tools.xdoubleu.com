// Command books serves the Books app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	books "tools.xdoubleu.com/apps/books/api"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("books",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			return books.NewStandalone(ctx, l, db, books.Settings{
				R2AccountID:     os.Getenv("R2_ACCOUNT_ID"),
				R2AccessKeyID:   os.Getenv("R2_ACCESS_KEY_ID"),
				R2SecretKey:     os.Getenv("R2_SECRET_ACCESS_KEY"),
				R2Bucket:        os.Getenv("R2_BUCKET"),
				HardcoverAPIKey: os.Getenv("HARDCOVER_API_KEY"),
			})
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("books stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
