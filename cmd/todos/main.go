// Command todos serves the Todos app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	todos "tools.xdoubleu.com/apps/todos/api"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("todos",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // Todos has no settings
			return todos.Standalone{Todos: todos.New(ctx, nil, l, config.Config{}, db)}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("todos stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
