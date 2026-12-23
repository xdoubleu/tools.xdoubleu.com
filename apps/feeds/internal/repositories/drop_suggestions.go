package repositories

import (
	"context"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/feeds/internal/domain"
	"tools.xdoubleu.com/internal/kit/database"
	"tools.xdoubleu.com/internal/kit/database/postgres"
)

// ListDropSuggestions returns the user's feeds that fail to poll at least
// c.MinFailures times in a row, or whose ingested, unfiltered items
// published since c.Since number at least c.MinItems with at least
// c.MinDismissedPct percent dismissed. Feeds whose suggestion the user
// dismissed are left out. Failing feeds first, then the most dismissed.
func (repo *FeedsRepository) ListDropSuggestions(
	ctx context.Context,
	userID string,
	c domain.DropCriteria,
) ([]domain.DropSuggestion, error) {
	query := `
		WITH counts AS (
		    SELECT i.feed_id, count(*) AS item_count,
		        count(*) FILTER (WHERE NOT ` + notDismissedCond + `) AS dismissed_count
		    FROM feeds.items i
		    JOIN feeds.feeds f ON f.id = i.feed_id
		    WHERE f.user_id = $1 AND i.published_at >= $2
		      AND i.ingest_error IS NULL AND i.filtered_at IS NULL
		    GROUP BY i.feed_id
		),
		candidates AS (
		    SELECT f.id, f.title, COALESCE(f.url, '') AS url,
		        f.consecutive_failures, COALESCE(f.last_error, '') AS last_error,
		        COALESCE(c.item_count, 0) AS item_count,
		        COALESCE(c.dismissed_count, 0) AS dismissed_count,
		        f.consecutive_failures >= $3 AS failing
		    FROM feeds.feeds f
		    LEFT JOIN counts c ON c.feed_id = f.id
		    WHERE f.user_id = $1
		)
		SELECT id, title, url,
		    CASE WHEN failing THEN $6 ELSE $7 END,
		    consecutive_failures, last_error, item_count, dismissed_count
		FROM candidates
		WHERE (failing OR (item_count >= $4
		        AND dismissed_count * 100 >= item_count * $5))
		  AND NOT EXISTS (
		      SELECT 1 FROM feeds.dismissed_drop_suggestions d
		      WHERE d.user_id = $1 AND d.feed_id = candidates.id
		  )
		ORDER BY failing DESC,
		    dismissed_count::float8 / NULLIF(item_count, 0) DESC NULLS LAST,
		    title, id
	`
	rows, err := repo.db.Query(
		ctx, query, userID, c.Since, c.MinFailures, c.MinItems,
		c.MinDismissedPct, domain.DropReasonFailing, domain.DropReasonDismissed,
	)
	if err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	defer rows.Close()

	var out []domain.DropSuggestion
	for rows.Next() {
		var s domain.DropSuggestion
		if scanErr := rows.Scan(
			&s.FeedID, &s.FeedTitle, &s.FeedURL, &s.Reason,
			&s.ConsecutiveFailures, &s.LastError, &s.ItemCount, &s.DismissedCount,
		); scanErr != nil {
			return nil, postgres.PgxErrorToHTTPError(scanErr)
		}
		out = append(out, s)
	}
	if err = rows.Err(); err != nil {
		return nil, postgres.PgxErrorToHTTPError(err)
	}
	return out, nil
}

// DismissDropSuggestion records that the user doesn't want feedID suggested
// for dropping again; dismissing twice is a no-op. Returns
// database.ErrResourceNotFound when feedID isn't the user's.
func (repo *FeedsRepository) DismissDropSuggestion(
	ctx context.Context,
	userID string,
	feedID uuid.UUID,
) error {
	query := `
		WITH f AS (
		    SELECT id FROM feeds.feeds WHERE id = $2 AND user_id = $1
		),
		ins AS (
		    INSERT INTO feeds.dismissed_drop_suggestions (user_id, feed_id)
		    SELECT $1, f.id FROM f
		    ON CONFLICT DO NOTHING
		)
		SELECT EXISTS (SELECT 1 FROM f)
	`
	var owned bool
	if err := repo.db.QueryRow(ctx, query, userID, feedID).Scan(&owned); err != nil {
		return postgres.PgxErrorToHTTPError(err)
	}
	if !owned {
		return database.ErrResourceNotFound
	}
	return nil
}
