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
			return books.NewStandalone(ctx, l, db, settingsFromEnv())
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("books stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func settingsFromEnv() books.Settings {
	return books.Settings{
		R2Endpoint:      os.Getenv("BOOKS_R2_ENDPOINT"),
		R2AccessKeyID:   os.Getenv("BOOKS_R2_ACCESS_KEY_ID"),
		R2SecretKey:     os.Getenv("BOOKS_R2_SECRET_ACCESS_KEY"),
		R2Bucket:        os.Getenv("BOOKS_R2_BUCKET"),
		HardcoverAPIKey: os.Getenv("BOOKS_HARDCOVER_API_KEY"),
	}
}
