// Package family keeps who shares with whom. People manage their own family by
// inviting; other apps ask it for the family of a person.
package family

import (
	"context"
	"embed"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	familyhttp "tools.xdoubleu.com/apps/family/api/inbound/http"
	familydb "tools.xdoubleu.com/apps/family/api/internal/outbound/postgres"
	"tools.xdoubleu.com/apps/family/api/internal/services"
	"tools.xdoubleu.com/common/api/app"
	"tools.xdoubleu.com/common/api/auth"
	"tools.xdoubleu.com/common/api/config"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

//go:embed migrations/*.sql
var embedMigrations embed.FS

// Family is the app.
type Family struct {
	app.Base
	handler *familyhttp.Handler
}

// New returns the app on db.
func New(
	ctx context.Context,
	authService auth.Service,
	logger *slog.Logger,
	cfg config.Config,
	db postgres.DB,
	mailer services.Mailer,
) *Family {
	return &Family{
		Base:    app.NewBase(ctx, authService, logger, cfg),
		handler: familyhttp.New(services.New(familydb.New(db), mailer, logger), logger),
	}
}

func (a *Family) ApplyMigrations(ctx context.Context, db *pgxpool.Pool) error {
	return a.ApplyMigrationsFromFS(ctx, db, embedMigrations, a.GetName())
}

func (a *Family) GetName() string { return "family" }
