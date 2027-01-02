// Command taste serves the Taste app on its own.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/common/api/clients/consumptionclient"
	"tools.xdoubleu.com/common/api/clients/family"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/service"
)

const tasteURL = "https://taste.xdoubleu.com"

func main() {
	err := service.Run("taste",
		func(ctx context.Context, l *slog.Logger, db *pgxpool.Pool) service.App {
			cfg := config.New(l)
			cfg.WebURL = tasteURL
			cfg.APIURL = tasteURL
			families := family.NewClient(
				os.Getenv("FAMILY_ADDRESS"), os.Getenv("FAMILY_KEY"),
			)
			books := consumptionclient.NewClient(
				"books", os.Getenv("BOOKS_ADDRESS"), os.Getenv("BOOKS_KEY"),
			)
			feeds := consumptionclient.NewClient(
				"feeds", os.Getenv("FEEDS_ADDRESS"), os.Getenv("FEEDS_KEY"),
			)
			games := consumptionclient.NewClient(
				"games", os.Getenv("GAMES_ADDRESS"), os.Getenv("GAMES_KEY"),
			)
			movies := consumptionclient.NewClient(
				"movies", os.Getenv("MOVIES_ADDRESS"), os.Getenv("MOVIES_KEY"),
			)
			catalogs := taste.Catalogs{
				Books:     books.FindBook,
				Movies:    movies.FindTitle,
				Games:     games.FindGame,
				Feeds:     feeds.FindSource,
				Podcasts:  nil,
				WantBook:  books.WantBook,
				WantTitle: movies.WantTitle,
				SeenBook:  books.MarkBookSeen,
				SeenTitle: movies.MarkTitleSeen,
			}
			return taste.Standalone{
				Taste: taste.New(
					ctx, nil, l, cfg, db, families, nil, catalogs,
					books, feeds, games, movies,
				),
			}
		},
		os.Args[1:]...,
	)
	if err != nil {
		slog.Error("taste stopped", slog.Any("error", err))
		os.Exit(1)
	}
}
