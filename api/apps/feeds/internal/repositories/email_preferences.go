package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tools.xdoubleu.com/apps/feeds/internal/models"
	"tools.xdoubleu.com/internal/kit/database/postgres"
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
		INSERT INTO feeds.email_preferences (user_id, daily_email, unsubscribe_token)
		VALUES ($1, $2, replace(gen_random_uuid()::text, '-', ''))
		ON CONFLICT (user_id) DO UPDATE SET daily_email = EXCLUDED.daily_email
	`, userID, enabled)
	return err
}

// UnsubscribeByToken opts out the user owning token; it reports whether the
// token matched.
func (repo *EmailPreferencesRepository) UnsubscribeByToken(
	ctx context.Context,
	token string,
) (bool, error) {
	tag, err := repo.db.Exec(ctx,
		`UPDATE feeds.email_preferences SET daily_email = FALSE
		 WHERE unsubscribe_token = $1`,
		token,
	)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ListDailyDue returns the opted-in users with feeds who haven't been sent
// the daily email on day, creating missing preference rows.
func (repo *EmailPreferencesRepository) ListDailyDue(
	ctx context.Context,
	day time.Time,
) ([]models.DailyRecipient, error) {
	if _, err := repo.db.Exec(ctx, `
		INSERT INTO feeds.email_preferences (user_id, unsubscribe_token)
		SELECT DISTINCT user_id, replace(gen_random_uuid()::text, '-', '')
		FROM feeds.feeds
		ON CONFLICT (user_id) DO NOTHING
	`); err != nil {
		return nil, err
	}

	rows, err := repo.db.Query(ctx, `
		SELECT p.user_id, p.unsubscribe_token
		FROM feeds.email_preferences p
		WHERE p.daily_email
		  AND (p.last_sent_on IS NULL OR p.last_sent_on < $1::date)
		  AND EXISTS (SELECT 1 FROM feeds.feeds f WHERE f.user_id = p.user_id)
		ORDER BY p.user_id
	`, day)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.DailyRecipient
	for rows.Next() {
		var r models.DailyRecipient
		if err = rows.Scan(&r.UserID, &r.UnsubscribeToken); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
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
