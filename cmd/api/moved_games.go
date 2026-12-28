package main

import (
	"context"
	"errors"
	"log/slog"

	games "tools.xdoubleu.com/apps/games/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/consumption"
)

// movedGames is what Taste and programs such as Claude still read of Games here,
// from Games' own database.
type movedGames struct {
	movedApp

	games   *games.Games
	account func(ctx context.Context, userID string) (string, error)
}

func newMovedGames(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
) movedGames {
	app := games.New(ctx, authService, logger, cfg, ownDB(logger, cfg.GamesDBDsn, db))
	account := accountIn(db)
	return movedGames{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(account),
			migrate: cfg.GamesDBDsn == "",
		},
		games: app, account: account,
	}
}

// ListConsumption returns what userID played, for Taste. Someone without a Pocket ID
// account has nothing in Games.
func (g movedGames) ListConsumption(
	ctx context.Context, userID string,
) ([]consumption.Event, error) {
	account, err := g.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return g.games.ListConsumption(ctx, account)
}

// ListBacklog returns what userID still wants to play, for Taste.
func (g movedGames) ListBacklog(
	ctx context.Context, userID string,
) ([]consumption.BacklogItem, error) {
	account, err := g.account(ctx, userID)
	if errors.Is(err, errNotLinked) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return g.games.ListBacklog(ctx, account)
}

// FindGame looks a recommended game up, for Taste.
func (g movedGames) FindGame(
	ctx context.Context, userID, title string,
) (*consumption.CatalogMatch, error) {
	account, err := g.account(ctx, userID)
	if err != nil && !errors.Is(err, errNotLinked) {
		return nil, err
	}
	return g.games.FindGame(ctx, account, title)
}
