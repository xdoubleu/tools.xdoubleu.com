package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/kit/api/database/postgres"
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
	var enabled bool
	err := repo.db.QueryRow(ctx,
		`SELECT daily_email FROM feeds.email_preferences WHERE user_id = $1`,
		userID,
	).Scan(&enabled)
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
	_, err := repo.db.Exec(ctx, `
		INSERT INTO feeds.email_preferences (user_id, daily_email)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET daily_email = EXCLUDED.daily_email
	`, userID, enabled)
	return err
}

// ProblemEmailEnabled reports whether userID gets problem emails; users
// without a row are opted in.
func (repo *EmailPreferencesRepository) ProblemEmailEnabled(
	ctx context.Context,
	userID string,
) (bool, error) {
	var enabled bool
	err := repo.db.QueryRow(ctx,
		`SELECT problem_email FROM feeds.email_preferences WHERE user_id = $1`,
		userID,
	).Scan(&enabled)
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
	_, err := repo.db.Exec(ctx, `
		INSERT INTO feeds.email_preferences (user_id, problem_email)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET problem_email = EXCLUDED.problem_email
	`, userID, enabled)
	return err
}

// ListDailyDue returns the opted-in users with feeds who haven't been sent
// the daily email on day, creating missing preference rows.
func (repo *EmailPreferencesRepository) ListDailyDue(
	ctx context.Context,
	day time.Time,
) ([]string, error) {
	if _, err := repo.db.Exec(ctx, `
		INSERT INTO feeds.email_preferences (user_id)
		SELECT DISTINCT user_id
		FROM feeds.feeds
		ON CONFLICT (user_id) DO NOTHING
	`); err != nil {
		return nil, err
	}

	rows, err := repo.db.Query(ctx, `
		SELECT p.user_id
		FROM feeds.email_preferences p
		WHERE p.daily_email
		  AND (p.last_sent_on IS NULL OR p.last_sent_on < $1::date)
		  AND EXISTS (SELECT 1 FROM feeds.feeds f WHERE f.user_id = p.user_id)
		ORDER BY p.user_id
	`, day)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// MarkDailySent records that userID was handled for day.
func (repo *EmailPreferencesRepository) MarkDailySent(
	ctx context.Context,
	userID string,
	day time.Time,
) error {
	_, err := repo.db.Exec(ctx,
		`UPDATE feeds.email_preferences SET last_sent_on = $2::date
		 WHERE user_id = $1`,
		userID, day,
	)
	return err
}
