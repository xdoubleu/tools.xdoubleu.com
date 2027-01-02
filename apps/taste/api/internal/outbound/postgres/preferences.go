package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/taste/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

type PreferencesRepository struct {
	db postgres.DB
}

func NewPreferencesRepository(db postgres.DB) *PreferencesRepository {
	return &PreferencesRepository{db: db}
}

// EmailNewPicks reports whether userID wants an email for new picks; a user
// who never chose gets the default, on.
func (r *PreferencesRepository) EmailNewPicks(
	ctx context.Context,
	userID string,
) (bool, error) {
	enabled, err := sqlc.New(r.db).GetEmailNewPicks(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, postgres.PgxErrorToHTTPError(err)
	}
	return enabled, nil
}

// SetEmailNewPicks stores whether userID wants an email for new picks.
func (r *PreferencesRepository) SetEmailNewPicks(
	ctx context.Context,
	userID string,
	enabled bool,
) error {
	err := sqlc.New(r.db).SetEmailNewPicks(ctx, sqlc.SetEmailNewPicksParams{
		UserID:        userID,
		EmailNewPicks: enabled,
	})
	return postgres.PgxErrorToHTTPError(err)
}
