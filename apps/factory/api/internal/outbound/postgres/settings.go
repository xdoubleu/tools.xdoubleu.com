package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"tools.xdoubleu.com/apps/factory/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/kit/api/database/postgres"
)

// SettingsRepository holds the board-wide switches: one row.
type SettingsRepository struct {
	db postgres.DB
}

// PickupPaused reports whether auto pickup is paused for the whole board.
func (r *SettingsRepository) PickupPaused(ctx context.Context) (bool, error) {
	paused, err := sqlc.New(r.db).PickupPaused(ctx)
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return paused, nil
}

// ImageDigest is the job image digest last seen, empty if none yet.
func (r *SettingsRepository) ImageDigest(ctx context.Context) (string, error) {
	digest, err := sqlc.New(r.db).ImageDigest(ctx)
	if err != nil {
		return "", postgres.PgxErrorToHTTPError(err)
	}
	return digest, nil
}

// SetImageDigest records the job image digest last seen.
func (r *SettingsRepository) SetImageDigest(ctx context.Context, digest string) error {
	return sqlc.New(r.db).SetImageDigest(ctx, pgtype.Text{String: digest, Valid: true})
}

// SetPickupPaused pauses or resumes auto pickup for the whole board.
func (r *SettingsRepository) SetPickupPaused(ctx context.Context, paused bool) error {
	return sqlc.New(r.db).SetPickupPaused(ctx, paused)
}

// PathRulesBackfilled reports whether the one-off move of self-checked Testing
// tasks to Done has run.
func (r *SettingsRepository) PathRulesBackfilled(ctx context.Context) (bool, error) {
	done, err := sqlc.New(r.db).PathRulesBackfilled(ctx)
	if err != nil {
		return false, postgres.PgxErrorToHTTPError(err)
	}
	return done, nil
}

// SetPathRulesBackfilled records that the one-off backfill has run.
func (r *SettingsRepository) SetPathRulesBackfilled(ctx context.Context) error {
	return sqlc.New(r.db).SetPathRulesBackfilled(ctx)
}
