package main

import (
	"context"
	"log/slog"

	learningpaths "tools.xdoubleu.com/apps/learningpaths/api"
	"tools.xdoubleu.com/cmd/wiring"
	"tools.xdoubleu.com/kit/api/crypto"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
)

const learningpathsURL = "https://learningpaths.xdoubleu.com"

// newMovedLearningPaths keeps Learning paths' tools here, working in its own
// database. None of its jobs runs here: its own program runs them.
func newMovedLearningPaths(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	sealer *crypto.Sealer,
	booksApp wiring.BookSource,
	feedsApp wiring.FeedSource,
) movedApp {
	app := learningpaths.New(
		ctx, authService, logger, cfg,
		ownDB(logger, cfg.LearningPathsDBDsn, db), sealer,
		wiring.LearningBooks(booksApp), wiring.LearningFeeds(feedsApp),
	)
	return movedApp{
		App: app, MCPToolProvider: app.ToolsFor(accountIn(db)),
		migrate: cfg.LearningPathsDBDsn == "",
	}
}
