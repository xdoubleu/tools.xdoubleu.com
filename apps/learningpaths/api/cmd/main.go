// Command learningpaths serves the Learning paths app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	booksclient "tools.xdoubleu.com/common/api/clients/books"
	feedsclient "tools.xdoubleu.com/common/api/clients/feeds"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/service"
)

const webURL = "https://learningpaths.xdoubleu.com"

func main() {
	err := service.Run("learningpaths",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			//nolint:exhaustruct // the standalone app needs only its own settings
			cfg := config.Config{
				Env:                   config.ProdEnv,
				APIURL:                webURL,
				WebURL:                webURL,
				TodosAddress:          os.Getenv("TODOS_ADDRESS"),
				LearningPathsTodosKey: os.Getenv("TODOS_KEY"),
				BooksAddress:          os.Getenv("BOOKS_ADDRESS"),
				LearningPathsBooksKey: os.Getenv("BOOKS_KEY"),
				FeedsAddress:          os.Getenv("FEEDS_ADDRESS"),
				LearningPathsFeedsKey: os.Getenv("FEEDS_KEY"),
			}
			elsewhere := learningpaths.Elsewhere{
				Books: learningpaths.HTTPBooks(booksclient.NewClient(
					cfg.BooksAddress, cfg.LearningPathsBooksKey,
				)),
				Feeds: learningpaths.HTTPFeeds(feedsclient.NewClient(
					cfg.FeedsAddress, cfg.LearningPathsFeedsKey,
				)),
				Reminders: learningpaths.NewTodosReminders(
					db, cfg.TodosAddress, cfg.LearningPathsTodosKey, l,
				),
			}
			return learningpaths.NewStandalone(ctx, nil, l, db, cfg, elsewhere)
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("learning paths stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
