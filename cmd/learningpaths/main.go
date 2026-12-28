// Command learningpaths serves the Learning paths app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/platform/api/service"
)

func main() {
	err := service.Run("learningpaths",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			// Books, Feeds and Todoist can't be reached from here yet.
			//nolint:exhaustruct // nothing from elsewhere
			elsewhere := learningpaths.Elsewhere{}
			return learningpaths.NewStandalone(ctx, nil, l, db, elsewhere)
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("learning paths stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
