package app

import (
	"context"
	"embed"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/threading"
)

// backgroundLimit caps an app's concurrently running request-started tasks;
// generous, since some wait up to a minute on an EPUB parse.
const backgroundLimit = 32

// Base holds the fields and lifecycle helpers shared by every app; embed it.
type Base struct {
	Logger    *slog.Logger
	Ctx       context.Context
	CtxCancel context.CancelFunc
	Config    config.Config
	Auth      auth.Service
	// Background runs work a request starts but doesn't wait for; never use a
	// bare go statement for it.
	Background *threading.Background
}

// NewBase initialises the shared fields for an app; parentCtx is the
// process's root context, cancelled on SIGTERM.
func NewBase(
	parentCtx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
) Base {
	ctx, cancel := context.WithCancel(parentCtx)

	return Base{
		Logger:     logger,
		Ctx:        ctx,
		CtxCancel:  cancel,
		Config:     cfg,
		Auth:       authService,
		Background: threading.NewBackground(logger, backgroundLimit),
	}
}

// Shutdown cancels Ctx and drains Background until ctx is done. Apps with a
// job queue also wait for it.
func (b *Base) Shutdown(ctx context.Context) error {
	b.CtxCancel()
	return b.Background.Shutdown(ctx)
}

// SignIn is what the gate in front of the app asks who someone is.
func (b *Base) SignIn() auth.Service { return b.Auth }

func (b *Base) GetDisplayName() string { return "" }

func (b *Base) GetDomain() string { return "" }

// ApplyMigrationsFromFS runs goose migrations into schemaName. goose uses
// package globals, so it must never run concurrently across apps.
func (b *Base) ApplyMigrationsFromFS(
	ctx context.Context,
	db *pgxpool.Pool,
	migrations embed.FS,
	schemaName string,
) error {
	return b.ApplyMigrationsFromDir(ctx, db, migrations, "migrations", schemaName)
}

// ApplyMigrationsFromDir is ApplyMigrationsFromFS for an app that keeps more
// than one set of migrations, each in its own folder of migrations.
func (b *Base) ApplyMigrationsFromDir(
	ctx context.Context,
	db *pgxpool.Pool,
	migrations embed.FS,
	dir string,
	schemaName string,
) error {
	if _, err := db.Exec(
		ctx,
		fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaName),
	); err != nil {
		return err
	}

	goose.SetTableName(fmt.Sprintf("%s.goose_db_version", schemaName))
	goose.SetLogger(slog.NewLogLogger(b.Logger.Handler(), slog.LevelInfo))
	goose.SetBaseFS(migrations)

	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		return err
	}

	return goose.Up(stdlib.OpenDBFromPool(db), dir, goose.WithAllowMissing())
}
