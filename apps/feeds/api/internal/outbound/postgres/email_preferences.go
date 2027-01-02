package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/feeds/api/internal/outbound/postgres/sqlc"
	"tools.xdoubleu.com/common/api/kit/database/postgres"
)

// EmailPreferencesRepository stores per-user email opt-outs.
type EmailPreferencesRepository struct {
	db postgres.DB
}

// DailyEmailEnabled reports whether userID gets the daily email; users
// without a row are opted in.
func (repo *EmailPreferencesRepository) DailyEmailEnabled(
	ctx context.Context,
	userID string,
) (bool, error) {
	enabled, err := sqlc.New(repo.db).GetDailyEmailEnabled(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return enabled, err
}

// SetDailyEmail opts userID in or out of the daily email.
func (repo *EmailPreferencesRepository) SetDailyEmail(
	ctx context.Context,
	userID string,
	enabled bool,
) error {
	return sqlc.New(repo.db).SetDailyEmail(ctx, sqlc.SetDailyEmailParams{
		UserID:     userID,
		DailyEmail: enabled,
	})
}

// ProblemEmailEnabled reports whether userID gets problem emails; users
// without a row are opted in.
func (repo *EmailPreferencesRepository) ProblemEmailEnabled(
	ctx context.Context,
	userID string,
) (bool, error) {
	enabled, err := sqlc.New(repo.db).GetProblemEmailEnabled(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	return enabled, err
}

// SetProblemEmail opts userID in or out of problem emails.
func (repo *EmailPreferencesRepository) SetProblemEmail(
	ctx context.Context,
	userID string,
	enabled bool,
) error {
	return sqlc.New(repo.db).SetProblemEmail(ctx, sqlc.SetProblemEmailParams{
		UserID:       userID,
		ProblemEmail: enabled,
	})
}

// ListDailyDue returns the opted-in users with feeds who haven't been sent
// the daily email on day, creating missing preference rows.
func (repo *EmailPreferencesRepository) ListDailyDue(
	ctx context.Context,
	day time.Time,
) ([]string, error) {
	q := sqlc.New(repo.db)
	if err := q.CreateMissingEmailPreferences(ctx); err != nil {
		return nil, err
	}
	return q.ListDailyDue(ctx, day)
}

// MarkDailySent records that userID was handled for day.
func (repo *EmailPreferencesRepository) MarkDailySent(
	ctx context.Context,
	userID string,
	day time.Time,
) error {
	return sqlc.New(repo.db).MarkDailySent(ctx, sqlc.MarkDailySentParams{
		UserID:  userID,
		Column2: day,
	})
}
