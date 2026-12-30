package main

import (
	"context"
	"errors"
	"log/slog"

	taste "tools.xdoubleu.com/apps/taste/api"
	"tools.xdoubleu.com/kit/api/database/postgres"
	"tools.xdoubleu.com/platform/api/auth"
	"tools.xdoubleu.com/platform/api/config"
	"tools.xdoubleu.com/platform/api/family"
	"tools.xdoubleu.com/platform/api/jobqueue"
	"tools.xdoubleu.com/platform/api/notifications"
)

const tasteURL = "https://taste.xdoubleu.com"

// movedTaste is what the old server still has of Taste, reading its own
// database.
type movedTaste struct {
	movedApp

	taste *taste.Taste
	db    postgres.DB
}

// Start keeps Taste's jobs here: they need the people and their access, which
// only this server knows.
func (t movedTaste) Start() error {
	return errors.Join(jobqueue.CreateTable(t.taste.Ctx, t.db), t.taste.Start())
}

// newMovedTaste keeps Taste's tools and jobs here, working in Taste's own
// database.
func newMovedTaste(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	mail *notifications.Service,
	catalogs taste.Catalogs,
	sources ...taste.Source,
) movedTaste {
	own := ownDB(logger, cfg.TasteDBDsn, db)
	app := taste.New(
		ctx, authService, logger, cfg, own,
		family.NewClient(cfg.FamilyAddress, cfg.TasteFamilyKey),
		mail, catalogs, sources...,
	)
	return movedTaste{
		movedApp: movedApp{
			App: app, MCPToolProvider: app.ToolsFor(accountIn(db)),
			migrate: cfg.TasteDBDsn == "",
		},
		taste: app,
		db:    own,
	}
}
